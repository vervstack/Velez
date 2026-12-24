package settings

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"

	"github.com/docker/docker/api/types/container"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/cluster/env"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/selfswap"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

type daemonConfigDeps struct {
	filePath        string
	apiPort         string
	selfContainerID func() *string
	isBlocked       func(ctx context.Context) (bool, error)
	inspectOwn      func(ctx context.Context, id string) (container.InspectResponse, error)
	launch          func(ctx context.Context, own container.InspectResponse, apiPort string) error
}

// ConfigureDaemonConfig wires the self-swap launcher used by SetupDaemonConfig.
func (s *SettingsServiceImpl) ConfigureDaemonConfig(apiPort string) {
	cli := s.docker.Client()

	s.daemonCfg = &daemonConfigDeps{
		filePath:        selfswap.DaemonConfigContainerPath,
		apiPort:         apiPort,
		selfContainerID: env.GetContainerId,
		isBlocked: func(ctx context.Context) (bool, error) {
			return selfswap.IsAutoUpgradeBlocked(ctx, cli)
		},
		inspectOwn: func(ctx context.Context, id string) (container.InspectResponse, error) {
			return cli.ContainerInspect(ctx, id)
		},
		launch: func(ctx context.Context, own container.InspectResponse, port string) error {
			return selfswap.LaunchDaemonConfigMount(ctx, cli, own, port)
		},
	}
}

func (s *SettingsServiceImpl) GetDaemonConfig(_ context.Context) (domain.DaemonConfig, error) {
	if s.daemonCfg == nil {
		return domain.DaemonConfig{}, nil
	}

	content, err := os.ReadFile(s.daemonCfg.filePath)
	if errors.Is(err, fs.ErrNotExist) {
		return domain.DaemonConfig{}, nil
	}

	if err != nil {
		return domain.DaemonConfig{}, rerrors.Wrap(err, "error reading daemon.json")
	}

	return domain.DaemonConfig{IsMounted: true, Content: string(content)}, nil
}

func (s *SettingsServiceImpl) SetupDaemonConfig(ctx context.Context) error {
	if s.daemonCfg == nil {
		return rerrors.Wrap(user_errors.ErrDaemonConfigRequiresContainer)
	}

	current, err := s.GetDaemonConfig(ctx)
	if err != nil {
		return rerrors.Wrap(err)
	}

	if current.IsMounted {
		return nil
	}

	if s.daemonCfg.selfContainerID == nil || s.daemonCfg.selfContainerID() == nil {
		return rerrors.Wrap(user_errors.ErrDaemonConfigRequiresContainer)
	}

	selfID := *s.daemonCfg.selfContainerID()

	isBlocked, err := s.daemonCfg.isBlocked(ctx)
	if err != nil {
		return rerrors.Wrap(err, "error checking running self-upgrades")
	}

	if isBlocked {
		return rerrors.Wrap(user_errors.ErrDaemonConfigRestartInProgress)
	}

	own, err := s.daemonCfg.inspectOwn(ctx, selfID)
	if err != nil {
		return rerrors.Wrap(err, "error inspecting own container")
	}

	err = s.daemonCfg.launch(ctx, own, s.daemonCfg.apiPort)
	if err != nil {
		return rerrors.Wrap(err, "error launching daemon.json mount restart")
	}

	return nil
}

func (s *SettingsServiceImpl) SaveDaemonConfig(ctx context.Context, content string) (string, error) {
	current, err := s.GetDaemonConfig(ctx)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	if !current.IsMounted {
		return "", rerrors.Wrap(user_errors.ErrDaemonConfigNotMounted)
	}

	raw := []byte(content)
	if !json.Valid(raw) {
		return "", rerrors.Wrap(user_errors.ErrDaemonConfigInvalidJSON)
	}

	var formatted bytes.Buffer

	err = json.Indent(&formatted, raw, "", "  ")
	if err != nil {
		return "", rerrors.Wrap(user_errors.ErrDaemonConfigInvalidJSON)
	}

	formatted.WriteByte('\n')

	saved := formatted.String()

	// Single-file bind mounts pin the inode: never rename over the mount target,
	// always open with O_TRUNC and write in place.
	f, err := os.OpenFile(s.daemonCfg.filePath, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		return "", rerrors.Wrap(err, "error opening daemon.json for write")
	}

	_, err = f.WriteString(saved)

	closeErr := f.Close()

	if err != nil {
		return "", rerrors.Wrap(err, "error writing daemon.json")
	}

	if closeErr != nil {
		return "", rerrors.Wrap(closeErr, "error closing daemon.json")
	}

	return saved, nil
}
