package jobs

import (
	"context"
	"errors"
	"path"
	"time"

	"github.com/containerd/errdefs"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"github.com/google/uuid"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/storage"
	"go.vervstack.ru/Velez/internal/storage/environments"
)

const (
	webServerVolumeLoaderImage = "alpine"
	webServerVolumeLoaderPath  = "/webserver-config"
	webServerLoaderCleanup     = 10 * time.Second

	webServerBaseConfig = `user nginx;
worker_processes auto;
worker_rlimit_nofile 4096;

events {
    worker_connections 1024;
}

http {
    include /etc/nginx/mime.types;
    default_type application/octet-stream;

    log_format json_combined escape=json
        '{"time":"$time_iso8601","remote_addr":"$remote_addr","method":"$request_method",'
        '"uri":"$request_uri","domain":"$host","status":$status,"body_bytes_sent":$body_bytes_sent,'
        '"request_time":$request_time,"user_agent":"$http_user_agent","upstream_addr":"$upstream_addr",'
        '"upstream_status":"$upstream_status","upstream_response_time":"$upstream_response_time"}';
    access_log /var/log/nginx/access.log json_combined;

    server {
        listen 80 default_server;
        server_name _;
        location / {
            default_type text/plain;
            return 200 "WebServer is running\n";
        }
    }

    include /etc/nginx/conf.d/*.conf;
}
`
	// Rename the sample to end in .conf to include it on a later container start.
	webServerSampleConfig = `server {
    listen 80;
    server_name example.test;

    location / {
        root /usr/share/nginx/html;
        index index.html;
    }
}
`
)

type seedWebServerConfigJob struct {
	dataStorage storage.Storage
	runtimes    container_runtime.RuntimeResolver
	request     *velez_api.CreateWebServer_Request
}

func (j *seedWebServerConfigJob) Do(ctx context.Context) error {
	name := j.request.GetName()
	volumeName := domain.WebServerConfigVolumeName(name)
	environmentName := environments.DefaultEnvironmentName

	environment, err := environments.Resolve(ctx, j.dataStorage.Environments(), environmentName)
	if err != nil {
		return rerrors.Wrap(err, "error resolving WebServer environment")
	}

	runtime, err := j.runtimes.Runtime(ctx, environmentName)
	if err != nil {
		return rerrors.Wrap(err, "error resolving WebServer runtime")
	}

	volume := container_runtime.EnsureVolumeRequest{
		Name: volumeName,
		Labels: map[string]string{
			labels.SuffixLabel:            environment.Suffix,
			labels.VervServiceLabel:       name,
			labels.WebServerInstanceLabel: name,
		},
	}

	err = runtime.EnsureVolume(ctx, volume)
	if err != nil {
		return rerrors.Wrap(err, "error ensuring WebServer config volume")
	}

	return seedWebServerVolume(ctx, runtime, volumeName)
}

func seedWebServerVolume(
	ctx context.Context, runtime container_runtime.ContainerRuntime, volumeName string,
) (err error) {
	_, err = runtime.PullImage(ctx, webServerVolumeLoaderImage)
	if err != nil {
		return rerrors.Wrap(err, "error pulling WebServer config loader image")
	}

	cfg := &container.Config{
		Image:  webServerVolumeLoaderImage,
		Labels: map[string]string{labels.Sidecar: vervConfigLabelEnabled},
	}
	volume := mount.Mount{
		Type:   mount.TypeVolume,
		Source: volumeName,
		Target: webServerVolumeLoaderPath,
	}
	hostCfg := &container.HostConfig{Mounts: []mount.Mount{volume}, NetworkMode: noneNetwork}

	loaderReq := container_runtime.ContainerCreateRequest{
		ContainerName: "velez-webserver-config-" + uuid.NewString(),
		Config:        &container_runtime.ContainerConfig{Config: cfg},
		HostConfig:    &container_runtime.HostConfig{HostConfig: hostCfg},
	}

	loader, err := runtime.ContainerCreate(ctx, loaderReq)
	if err != nil {
		return rerrors.Wrap(err, "error creating WebServer config loader")
	}

	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), webServerLoaderCleanup)
		defer cancel()

		removeErr := runtime.Remove(cleanupCtx, loader.ID)
		if removeErr != nil {
			err = errors.Join(err, rerrors.Wrap(removeErr, "error removing WebServer config loader"))
		}
	}()

	return writeInitialWebServerConfig(ctx, runtime, loader.ID)
}

func writeInitialWebServerConfig(
	ctx context.Context, runtime container_runtime.ContainerRuntime, loaderId string,
) error {
	base := path.Join(webServerVolumeLoaderPath, domain.WebServerConfigFile)

	// The base config is written last. If it exists, the volume has already
	// been seeded, including if the operator enabled or removed the sample.
	_, err := runtime.CopyFromContainer(ctx, loaderId, base)
	if err == nil {
		return nil
	}

	if !errdefs.IsNotFound(err) {
		return rerrors.Wrap(err, "error checking WebServer base config")
	}

	sample := path.Join(webServerVolumeLoaderPath, domain.WebServerSampleFile)

	_, err = runtime.CopyFromContainer(ctx, loaderId, sample)
	if errdefs.IsNotFound(err) {
		err = runtime.CopyToContainer(ctx, loaderId, sample, []byte(webServerSampleConfig), defaultVolumeFileMode)
	}

	if err != nil {
		return rerrors.Wrap(err, "error seeding WebServer sample config")
	}

	err = runtime.CopyToContainer(ctx, loaderId, base, []byte(webServerBaseConfig), defaultVolumeFileMode)
	if err != nil {
		return rerrors.Wrap(err, "error seeding WebServer base config")
	}

	return nil
}
