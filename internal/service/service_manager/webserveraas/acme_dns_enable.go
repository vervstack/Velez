package webserveraas

import (
	"context"
	"strings"

	"github.com/docker/docker/api/types/mount"
	"go.redsock.ru/rerrors"
	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service/service_manager/container_manager"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage/environments"
	"google.golang.org/protobuf/proto"
)

//nolint:gocognit // coordinates validation, provisioning, and scheduling
func (s *Service) EnableAcmeDnsCerts(
	ctx context.Context, req *velez_api.EnableAcmeDnsCerts_Request,
) (string, string, error) {
	if req == nil {
		return "", "", rerrors.Wrap(user_errors.New("ACME request is required"))
	}

	req = proto.CloneOf(req)
	for i, name := range req.GetDomains() {
		req.GetDomains()[i] = strings.TrimSuffix(name, ".")
	}

	err := s.validateAcmeDns(ctx, req)
	if err != nil {
		return "", "", rerrors.Wrap(err)
	}

	// discover locks adoptionMu internally; it must run before taking the mutex here.
	refs, err := s.discover(ctx, req.GetName())
	if err != nil {
		return "", "", rerrors.Wrap(err)
	}

	s.adoptionMu.Lock()
	defer s.adoptionMu.Unlock()

	for _, ref := range refs {
		if req.GetEnvironment() != "" && req.GetEnvironment() != ref.environment {
			continue
		}

		info, found, inspectErr := ref.runtime.InspectAny(ctx, ref.containerRef)
		if inspectErr != nil {
			return "", "", rerrors.Wrap(inspectErr)
		}

		if !found {
			continue
		}

		if info.State == nil || !info.State.Running {
			return "", "", rerrors.Wrap(user_errors.ErrWebServerNotRunning)
		}

		volumeName := req.GetName() + "-acme"
		isAttached := false

		for _, item := range info.Mounts {
			if item.Name == volumeName && item.Destination == acmeConf && !item.RW {
				isAttached = true
			}
		}

		if info.Config == nil || (!container_manager.IsWebServerImage(info.Config.Image) && !isAttached) {
			return "", "", rerrors.Wrap(user_errors.New("ACME requires an nginx WebServer"))
		}

		env, resolveErr := environments.Resolve(ctx, s.dataStorage.Environments(), ref.environment)
		if resolveErr != nil {
			return "", "", rerrors.Wrap(resolveErr)
		}

		volume := container_runtime.EnsureVolumeRequest{
			Name: volumeName, Labels: map[string]string{labels.SuffixLabel: env.Suffix,
				labels.VervServiceLabel: req.GetName(), labels.WebServerInstanceLabel: req.GetName()},
		}

		err = ref.runtime.EnsureVolume(ctx, volume)
		if err != nil {
			return "", "", rerrors.Wrap(err, "error ensuring ACME volume")
		}

		err = initializeAcmeVolume(ctx, ref.runtime, volumeName)
		if err != nil {
			return "", "", rerrors.Wrap(err)
		}

		if !isAttached {
			replacer, ok := ref.runtime.(container_runtime.ContainerMountReplacer)
			if !ok {
				return "", "", rerrors.Wrap(user_errors.New("container runtime cannot attach ACME volume"))
			}

			for _, item := range info.Mounts {
				if item.Destination == acmeConf || item.Destination == acmeWebroot {
					return "", "", rerrors.Wrap(user_errors.New("ACME mount path already in use"))
				}
			}

			mounts := []mount.Mount{
				{Type: mount.TypeVolume, Source: volumeName, Target: acmeConf, ReadOnly: true,
					VolumeOptions: &mount.VolumeOptions{Subpath: dnsConfSubpath}},
				{Type: mount.TypeVolume, Source: volumeName, Target: acmeWebroot, ReadOnly: true,
					VolumeOptions: &mount.VolumeOptions{Subpath: dnsWwwSubpath}},
			}

			err = replacer.ReplaceContainerMounts(ctx, info, mounts)
			if err != nil {
				return "", "", rerrors.Wrap(err, "error attaching ACME volume")
			}
		}

		token, tokenErr := writeAcmeDnsToken(ctx, ref.runtime, volumeName)
		if tokenErr != nil {
			return "", "", rerrors.Wrap(tokenErr)
		}

		job := acmeDnsJob(req, ref.environment, strings.TrimPrefix(info.Name, "/"), token)

		err = s.cronService.Upsert(ctx, job)
		if err != nil {
			return "", "", rerrors.Wrap(err)
		}

		run := &velez_api.RunCronJob_Request{ServiceName: req.GetName(), Environment: ref.environment, Name: volumeName}

		_, err = s.cronService.RunCronJob(ctx, run)
		if err != nil {
			return "", "", rerrors.Wrap(err)
		}

		return volumeName, acmeConf + "/live/" + req.GetDomains()[0], nil
	}

	return "", "", rerrors.Wrap(user_errors.ErrWebServerNotFound)
}
