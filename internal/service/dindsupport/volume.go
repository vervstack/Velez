package dindsupport

import (
	"context"
	"io/fs"
	"path"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"github.com/google/uuid"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

const (
	certPath = "/certs"
)

func MaterializeCertsVolume(
	ctx context.Context, rt container_runtime.ContainerRuntime, store secrets.Store, name string,
) error {
	p, found, err := ReadPKI(ctx, store, name)
	if err != nil {
		return rerrors.Wrap(err)
	}

	if !found {
		return rerrors.Wrap(user_errors.ErrDindCertificateNotFound)
	}

	volumeName := domain.DindCertsVolumeName(name)
	volume := container_runtime.EnsureVolumeRequest{Name: volumeName}

	err = rt.EnsureVolume(ctx, volume)
	if err != nil {
		return rerrors.Wrap(err)
	}

	_, err = rt.PullImage(ctx, "alpine")
	if err != nil {
		return rerrors.Wrap(err)
	}

	cfg := &container.Config{Image: "alpine", Cmd: []string{"sleep", "120"}}
	host := &container.HostConfig{Mounts: []mount.Mount{{Type: mount.TypeVolume, Source: volumeName, Target: certPath}}}
	create := container_runtime.ContainerCreateRequest{
		Config:        &container_runtime.ContainerConfig{Config: cfg},
		HostConfig:    &container_runtime.HostConfig{HostConfig: host},
		ContainerName: "dind-cert-init-" + name + "-" + uuid.NewString(),
	}

	created, err := rt.ContainerCreate(ctx, create)
	if err != nil {
		return rerrors.Wrap(err)
	}

	defer func() { _ = rt.Remove(context.WithoutCancel(ctx), created.ID) }()

	err = rt.Start(ctx, created.ID)
	if err != nil {
		return rerrors.Wrap(err)
	}

	files := []struct {
		name, content string
		mode          fs.FileMode
	}{{"ca.pem", p.CACertPEM, 0644}, {"server-cert.pem", p.ServerCertPEM, 0644}, {"server-key.pem", p.ServerKeyPEM, 0600}}
	for _, file := range files {
		err = rt.CopyToContainer(ctx, created.ID, path.Join(certPath, file.name), []byte(file.content), file.mode)
		if err != nil {
			return rerrors.Wrap(err)
		}
	}

	return nil
}
