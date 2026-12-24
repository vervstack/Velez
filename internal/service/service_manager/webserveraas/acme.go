package webserveraas

import (
	"context"
	"net/mail"
	"regexp"
	"strconv"
	"strings"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"github.com/google/uuid"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service/service_manager/container_manager"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage/environments"
)

const (
	acmeWebroot = "/var/www/certbot"
	acmeConf    = "/etc/letsencrypt"
	acmeNginx   = "nginx"
	acmeReload  = "reload"

	minimumHostLabels     = 2
	acmeBaseArgumentCount = 9
)

var acmeHostLabel = regexp.MustCompile(`^[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)

func validateAcme(req *velez_api.EnableAcmeCerts_Request) error {
	if req.GetName() == "" || len(req.GetDomains()) == 0 {
		return user_errors.New("name and at least one domain are required")
	}

	address, err := mail.ParseAddress(req.GetEmail())
	if err != nil || address.Address != req.GetEmail() {
		return user_errors.New("a valid email is required")
	}

	for _, host := range req.GetDomains() {
		if len(host) > 253 || strings.Contains(host, ":") {
			return user_errors.New("invalid ACME hostname: " + host)
		}

		parts := strings.Split(host, ".")
		if len(parts) < minimumHostLabels {
			return user_errors.New("invalid ACME hostname: " + host)
		}

		for _, part := range parts {
			if !acmeHostLabel.MatchString(part) {
				return user_errors.New("invalid ACME hostname: " + host)
			}
		}
	}

	return nil
}

func acmeJob(req *velez_api.EnableAcmeCerts_Request, environment, containerName string) *velez_api.CronJob {
	volumeName := req.GetName() + "-acme"
	command := make([]string, 0, acmeBaseArgumentCount+len(req.GetDomains())*minimumHostLabels)

	command = append(command, "certonly", "--webroot", "--webroot-path", acmeWebroot, "--email", req.GetEmail(),
		"--agree-tos", "--no-eff-email", "--keep-until-expiring")

	if req.GetServer() != "" {
		command = append(command, "--server", req.GetServer(), "--no-verify-ssl")
	}

	for _, domain := range req.GetDomains() {
		command = append(command, "-d", domain)
	}

	www, conf := "www", "conf"

	return &velez_api.CronJob{
		Name: volumeName, ServiceName: req.GetName(), Environment: environment,
		Schedule: "17 3 * * *", Image: "certbot/certbot", Command: command,
		Volumes: []*velez_api.Volume{
			{VolumeName: volumeName, ContainerPath: acmeWebroot, Subpath: &www},
			{VolumeName: volumeName, ContainerPath: acmeConf, Subpath: &conf},
		},
		OnSuccess: []*velez_api.CronHook{{Exec: &velez_api.CronExec{
			ContainerName: containerName, Command: []string{acmeNginx, "-s", acmeReload},
		}}},
	}
}

//nolint:gocognit // coordinates validation, provisioning, and scheduling
func (s *Service) EnableAcmeCerts(ctx context.Context, req *velez_api.EnableAcmeCerts_Request) (string, error) {
	err := validateAcme(req)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	// discover locks adoptionMu internally; it must run before taking the mutex here.
	refs, err := s.discover(ctx, req.GetName())
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	s.adoptionMu.Lock()
	defer s.adoptionMu.Unlock()

	for _, ref := range refs {
		if req.GetEnvironment() != "" && req.GetEnvironment() != ref.environment {
			continue
		}

		info, found, inspectErr := ref.runtime.InspectAny(ctx, ref.containerRef)
		if inspectErr != nil {
			return "", rerrors.Wrap(inspectErr)
		}

		if !found {
			continue
		}

		if info.State == nil || !info.State.Running {
			return "", rerrors.Wrap(user_errors.ErrWebServerNotRunning)
		}

		volumeName := req.GetName() + "-acme"
		isAttached := false

		for _, item := range info.Mounts {
			if item.Name == volumeName && item.Destination == acmeConf && !item.RW {
				isAttached = true
			}
		}

		if info.Config == nil || (!container_manager.IsWebServerImage(info.Config.Image) && !isAttached) {
			return "", user_errors.New("ACME requires an nginx WebServer")
		}

		env, resolveErr := environments.Resolve(ctx, s.dataStorage.Environments(), ref.environment)
		if resolveErr != nil {
			return "", rerrors.Wrap(resolveErr)
		}

		volume := container_runtime.EnsureVolumeRequest{
			Name: volumeName, Labels: map[string]string{labels.SuffixLabel: env.Suffix,
				labels.VervServiceLabel: req.GetName(), labels.WebServerInstanceLabel: req.GetName()},
		}

		err = ref.runtime.EnsureVolume(ctx, volume)
		if err != nil {
			return "", rerrors.Wrap(err, "error ensuring ACME volume")
		}

		err = initializeAcmeVolume(ctx, ref.runtime, volumeName)
		if err != nil {
			return "", rerrors.Wrap(err)
		}

		if !isAttached {
			replacer, ok := ref.runtime.(container_runtime.ContainerMountReplacer)
			if !ok {
				return "", user_errors.New("container runtime cannot attach ACME volume")
			}

			for _, item := range info.Mounts {
				if item.Destination == acmeConf || item.Destination == acmeWebroot {
					return "", user_errors.New("ACME mount path already in use")
				}
			}

			mounts := []mount.Mount{
				{Type: mount.TypeVolume, Source: volumeName, Target: acmeConf, ReadOnly: true,
					VolumeOptions: &mount.VolumeOptions{Subpath: "conf"}},
				{Type: mount.TypeVolume, Source: volumeName, Target: acmeWebroot, ReadOnly: true,
					VolumeOptions: &mount.VolumeOptions{Subpath: "www"}},
			}

			err = replacer.ReplaceContainerMounts(ctx, info, mounts)
			if err != nil {
				return "", rerrors.Wrap(err, "error attaching ACME volume")
			}
		}

		job := acmeJob(req, ref.environment, strings.TrimPrefix(info.Name, "/"))

		err = s.cronService.Upsert(ctx, job)
		if err != nil {
			return "", rerrors.Wrap(err)
		}

		run := &velez_api.RunCronJob_Request{ServiceName: req.GetName(), Environment: ref.environment, Name: volumeName}

		_, err = s.cronService.RunCronJob(ctx, run)
		if err != nil {
			return "", rerrors.Wrap(err)
		}

		return volumeName, nil
	}

	return "", rerrors.Wrap(user_errors.ErrWebServerNotFound)
}

func initializeAcmeVolume(ctx context.Context, runtime container_runtime.ContainerRuntime, volumeName string) error {
	_, err := runtime.PullImage(ctx, "alpine")
	if err != nil {
		return rerrors.Wrap(err)
	}

	cfg := &container.Config{Image: "alpine", Cmd: []string{"mkdir", "-p", "/acme/www", "/acme/conf"}}
	host := &container.HostConfig{Mounts: []mount.Mount{{Type: mount.TypeVolume, Source: volumeName, Target: "/acme"}}}
	create := container_runtime.ContainerCreateRequest{
		Config: &container_runtime.ContainerConfig{Config: cfg}, HostConfig: &container_runtime.HostConfig{HostConfig: host},
		ContainerName: "acme-init-" + uuid.NewString(),
	}

	created, err := runtime.ContainerCreate(ctx, create)
	if err != nil {
		return rerrors.Wrap(err)
	}

	defer func() { _ = runtime.Remove(context.WithoutCancel(ctx), created.ID) }()

	err = runtime.Start(ctx, created.ID)
	if err != nil {
		return rerrors.Wrap(err)
	}

	waiter, ok := runtime.(interface {
		Wait(ctx context.Context, id string) (int32, error)
	})
	if !ok {
		return user_errors.New("container runtime cannot wait for ACME initialization")
	}

	status, err := waiter.Wait(ctx, created.ID)
	if err != nil {
		return rerrors.Wrap(err)
	}

	if status != 0 {
		return user_errors.New("ACME volume initialization exited with status " + strconv.Itoa(int(status)))
	}

	return nil
}

func (s *Service) DisableAcmeCerts(ctx context.Context, req *velez_api.DisableAcmeCerts_Request) error {
	if req.GetName() == "" {
		return rerrors.Wrap(user_errors.ErrWebServerNotFound)
	}

	// discover locks adoptionMu internally; it must run before taking the mutex here.
	refs, err := s.discover(ctx, req.GetName())
	if err != nil {
		return rerrors.Wrap(err)
	}

	s.adoptionMu.Lock()
	defer s.adoptionMu.Unlock()

	var selected *instanceRef

	for i := range refs {
		ref := &refs[i]

		if req.GetEnvironment() != "" && req.GetEnvironment() != ref.environment {
			continue
		}

		if selected != nil {
			return user_errors.New("specify the WebServer environment")
		}

		selected = ref
	}

	if selected == nil {
		return rerrors.Wrap(user_errors.ErrWebServerNotFound)
	}

	deleteRequest := &velez_api.DeleteCronJob_Request{
		ServiceName: req.GetName(), Environment: selected.environment, Name: req.GetName() + "-acme",
	}

	_, err = s.cronService.DeleteCronJob(ctx, deleteRequest)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}
