package selfswap

import (
	"context"
	"errors"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/containerd/errdefs"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/docker/client"
	"github.com/rs/zerolog/log"
	"go.redsock.ru/rerrors"
)

const (
	dockerOpTimeout = 30 * time.Second
)

//nolint:forbidigo // internal supervisor error
var errAutoUpgradeParams = rerrors.New("invalid self-upgrade supervisor parameters")

func RunAutoUpgrade(ctx context.Context) error {
	st, err := settingsFromEnv()
	if err != nil {
		return rerrors.Wrap(err)
	}

	healthUrl, err := url.Parse(os.Getenv(envAutoHealthUrl))
	if err != nil || st.image == "" || st.healthTimeout <= 0 ||
		healthUrl.Scheme != "http" || healthUrl.Hostname() != loopbackHost || healthUrl.Port() == "" {
		return rerrors.Wrap(errAutoUpgradeParams)
	}

	cli, err := client.NewClientWithOpts(client.WithHost("unix://"+supervisorSocket), client.WithAPIVersionNegotiation())
	if err != nil {
		return rerrors.Wrap(err, "error connecting supervisor to Docker")
	}

	defer func() {
		_ = cli.Close()
	}()

	s := &swapper{cli: cli, settings: st}

	return s.runAutoUpgrade(ctx, healthUrl)
}

func (s *swapper) runAutoUpgrade(ctx context.Context, healthUrl *url.URL) error {
	prepareCtx, cancel := context.WithTimeout(ctx, dockerOpTimeout)
	defer cancel()

	old, err := s.cli.ContainerInspect(prepareCtx, s.settings.targetContainerId)
	if err != nil {
		return rerrors.Wrap(err, "error inspecting Velez before self-upgrade")
	}

	err = validateAutoTarget(old)
	if err != nil {
		return rerrors.Wrap(err)
	}

	for _, name := range []string{autoReplacementName, autoBackupName} {
		_, err = s.cli.ContainerInspect(prepareCtx, name)
		if err == nil {
			return rerrors.Wrap(errAutoUpgradeParams, "self-upgrade names are occupied")
		}

		if !errdefs.IsNotFound(err) {
			return rerrors.Wrap(err, "error checking self-upgrade names")
		}
	}

	_, err = s.cli.ImageInspect(prepareCtx, s.settings.image)
	if err != nil {
		return rerrors.Wrap(err, "error verifying target image before cutover")
	}

	originalName := containerName(old.Name)
	config, hostConfig, endpoints := cloneAutoConfig(&old, s.settings.image)
	appendExtraBinds(hostConfig, s.settings.extraBinds)

	if s.settings.ensureHostDaemonJSON {
		err = ensureHostDaemonJSONFile(supervisorHostDaemonJSON)
		if err != nil {
			return rerrors.Wrap(err)
		}
	}

	var replacementId string

	err = settleAutoUpgrade(func() error {
		var swapErr error

		replacementId, swapErr = s.startAutoReplacement(ctx, old.ID, config, hostConfig, endpoints)
		if swapErr != nil {
			return rerrors.Wrap(swapErr)
		}

		swapErr = waitAutoHealth(ctx, s.cli, replacementId, healthUrl, s.settings.healthTimeout)
		if swapErr != nil {
			return rerrors.Wrap(swapErr, "replacement failed its health check")
		}

		return nil
	}, func() error {
		return s.promoteAutoReplacement(ctx, old.ID, replacementId, originalName)
	}, func() error {
		return s.rollbackAutoUpgrade(ctx, old, replacementId)
	})
	if err != nil {
		return rerrors.Wrap(err)
	}

	log.Ctx(ctx).Info().Str("container", originalName).Str("image", s.settings.image).Msg("self-upgrade completed")

	return nil
}

func settleAutoUpgrade(startAndCheck, promote, rollback func() error) error {
	err := startAndCheck()
	if err == nil {
		err = promote()
	}

	if err == nil {
		return nil
	}

	return rerrors.Wrap(errors.Join(err, rollback()))
}

func (s *swapper) startAutoReplacement(
	ctx context.Context,
	oldId string,
	config *container.Config,
	hostConfig *container.HostConfig,
	endpoints *network.NetworkingConfig,
) (string, error) {
	stopCtx, cancel := context.WithTimeout(ctx, dockerOpTimeout+time.Duration(stopTimeout)*time.Second)
	defer cancel()

	// Docker's "always" policy could restart a manually stopped backup after a daemon restart.
	err := s.stopContainer(stopCtx, oldId)
	if err != nil {
		return "", rerrors.Wrap(err, "error stopping old Velez")
	}

	startCtx, cancelStart := context.WithTimeout(ctx, dockerOpTimeout)
	defer cancelStart()

	created, err := s.cli.ContainerCreate(startCtx, config, hostConfig, endpoints, nil, autoReplacementName)
	if err != nil {
		return "", rerrors.Wrap(err, "error creating replacement Velez")
	}

	startOptions := container.StartOptions{}

	err = s.cli.ContainerStart(startCtx, created.ID, startOptions)
	if err != nil {
		return created.ID, rerrors.Wrap(err, "error starting replacement Velez")
	}

	return created.ID, nil
}

func (s *swapper) promoteAutoReplacement(ctx context.Context, oldId, replacementId, originalName string) error {
	ctx, cancel := context.WithTimeout(ctx, dockerOpTimeout)
	defer cancel()

	err := s.cli.ContainerRename(ctx, oldId, autoBackupName)
	if err != nil {
		return rerrors.Wrap(err, "error naming old Velez backup")
	}

	err = s.cli.ContainerRename(ctx, replacementId, originalName)
	if err != nil {
		return rerrors.Wrap(err, "error promoting replacement Velez")
	}

	return nil
}

func (s *swapper) rollbackAutoUpgrade(ctx context.Context, old container.InspectResponse, replacementId string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), rollbackOpTimeout)
	defer cancel()

	log.Ctx(ctx).Warn().Str("container", containerName(old.Name)).Msg("rolling back Velez self-upgrade")

	removeErr := s.removeAutoReplacement(ctx, old.ID, replacementId)
	nameErr := s.restoreAutoName(ctx, old)

	update := container.UpdateConfig{RestartPolicy: old.HostConfig.RestartPolicy}
	_, policyErr := s.cli.ContainerUpdate(ctx, old.ID, update)

	startOptions := container.StartOptions{}
	startErr := s.cli.ContainerStart(ctx, old.ID, startOptions)

	err := errors.Join(removeErr, nameErr, policyErr, startErr)
	if err != nil {
		return rerrors.Wrap(err, "error rolling back Velez self-upgrade")
	}

	log.Ctx(ctx).Info().Str("container", containerName(old.Name)).Msg("previous Velez restarted")

	return nil
}

func (s *swapper) removeAutoReplacement(ctx context.Context, oldId, replacementId string) error {
	if replacementId == "" {
		found, err := s.cli.ContainerInspect(ctx, autoReplacementName)
		if errdefs.IsNotFound(err) {
			return nil
		}

		if err != nil {
			return rerrors.Wrap(err, "error finding replacement during rollback")
		}

		if found.Config == nil || found.Config.Labels[autoPreviousIdLabel] != oldId {
			return nil
		}

		replacementId = found.ID
	}

	options := container.RemoveOptions{Force: true}

	err := s.cli.ContainerRemove(ctx, replacementId, options)
	if err != nil && !errdefs.IsNotFound(err) {
		return rerrors.Wrap(err, "error removing replacement Velez")
	}

	return nil
}

func (s *swapper) restoreAutoName(ctx context.Context, old container.InspectResponse) error {
	current, err := s.cli.ContainerInspect(ctx, old.ID)
	if err != nil {
		return rerrors.Wrap(err, "error inspecting old Velez during rollback")
	}

	if current.Name == old.Name {
		return nil
	}

	err = s.cli.ContainerRename(ctx, old.ID, containerName(old.Name))
	if err != nil {
		return rerrors.Wrap(err, "error restoring old Velez name")
	}

	return nil
}

func cloneAutoConfig(old *container.InspectResponse, image string) (
	*container.Config, *container.HostConfig, *network.NetworkingConfig,
) {
	config, hostConfig, endpoints := cloneConfig(old, image)

	config.Labels[autoPreviousIdLabel] = old.ID
	config.Labels[autoOriginalNameLabel] = containerName(old.Name)

	// Velez discovers its container id via the default Docker hostname.
	if config.Hostname != "" && strings.HasPrefix(old.ID, config.Hostname) {
		config.Hostname = ""
	}

	if endpoints != nil {
		for name, endpoint := range endpoints.EndpointsConfig {
			source := old.NetworkSettings.Networks[name]

			endpoint.IPAMConfig = source.IPAMConfig
			endpoint.MacAddress = source.MacAddress
			endpoint.DriverOpts = source.DriverOpts
			endpoint.GwPriority = source.GwPriority
		}
	}

	preserveAnonymousVolumes(hostConfig, old.Mounts)

	return config, hostConfig, endpoints
}

func preserveAnonymousVolumes(config *container.HostConfig, mounted []container.MountPoint) {
	config.Binds = append([]string(nil), config.Binds...)
	config.Mounts = append([]mount.Mount(nil), config.Mounts...)

	for _, existing := range mounted {
		if existing.Type == mount.TypeVolume && existing.Name != "" {
			preserveVolume(config, existing)
		}
	}
}

func preserveVolume(config *container.HostConfig, existing container.MountPoint) {
	for i := range config.Mounts {
		entry := &config.Mounts[i]
		if entry.Target == existing.Destination {
			entry.Source = existing.Name

			return
		}
	}

	for i, bind := range config.Binds {
		if bind == existing.Destination {
			config.Binds[i] = existing.Name + ":" + bind

			return
		}

		parts := strings.Split(bind, ":")
		if len(parts) >= 2 && parts[1] == existing.Destination {
			return
		}
	}

	entry := mount.Mount{
		Type:     mount.TypeVolume,
		Source:   existing.Name,
		Target:   existing.Destination,
		ReadOnly: !existing.RW,
	}

	config.Mounts = append(config.Mounts, entry)
}
