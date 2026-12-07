package cronjobs

import (
	"context"
	"io"
	"strconv"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/api/types/mount"
	"github.com/docker/docker/client"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
)

const (
	cleanupTimeout = 30 * time.Second
)

type Executor struct {
	client client.APIClient
}

func NewExecutor(cli client.APIClient) *Executor {
	return &Executor{client: cli}
}

func (e *Executor) Run(ctx context.Context, job *velez_api.CronJob, started time.Time) (int32, error) {
	pullOptions := image.PullOptions{}

	reader, err := e.client.ImagePull(ctx, job.GetImage(), pullOptions)
	if err != nil {
		return 0, rerrors.Wrap(err, "error pulling cron image")
	}

	_, err = io.Copy(io.Discard, reader)

	closeErr := reader.Close()

	if err != nil {
		return 0, rerrors.Wrap(err, "error reading image pull")
	}

	if closeErr != nil {
		return 0, rerrors.Wrap(closeErr, "error closing image pull")
	}

	env := make([]string, 0, len(job.GetEnv()))
	for key, value := range job.GetEnv() {
		env = append(env, key+"="+value)
	}

	labels := map[string]string{
		"velez.cron.name":        job.GetName(),
		"velez.cron.service":     job.GetServiceName(),
		"velez.cron.environment": job.GetEnvironment(),
	}
	config := &container.Config{Image: job.GetImage(), Cmd: job.GetCommand(), Env: env, Labels: labels}
	mounts := make([]mount.Mount, 0, len(job.GetVolumes()))

	for _, volume := range job.GetVolumes() {
		options := &mount.VolumeOptions{Subpath: volume.GetSubpath()}
		item := mount.Mount{
			Type: mount.TypeVolume, Source: volume.GetVolumeName(), Target: volume.GetContainerPath(),
			ReadOnly: volume.GetIsReadOnly(), VolumeOptions: options,
		}

		mounts = append(mounts, item)
	}

	hostConfig := &container.HostConfig{Mounts: mounts, RestartPolicy: container.RestartPolicy{Name: "no"}}
	name := job.GetServiceName() + "-cron-" + job.GetName() + "-" + strconv.FormatInt(started.UTC().UnixNano(), 10)

	created, err := e.client.ContainerCreate(ctx, config, hostConfig, nil, nil, name)
	if err != nil {
		return 0, rerrors.Wrap(err, "error creating cron container")
	}
	defer e.remove(created.ID)

	startOptions := container.StartOptions{}

	err = e.client.ContainerStart(ctx, created.ID, startOptions)
	if err != nil {
		return 0, rerrors.Wrap(err, "error starting cron container")
	}

	status, failures := e.client.ContainerWait(ctx, created.ID, container.WaitConditionNotRunning)
	select {
	case err = <-failures:
		if err != nil {
			return 0, rerrors.Wrap(err, "error waiting for cron container")
		}
	case result := <-status:
		if result.Error != nil {
			return 0, rerrors.Wrap(errWait, result.Error.Message)
		}

		return int32(result.StatusCode), nil
	case <-ctx.Done():
		return 0, rerrors.Wrap(ctx.Err())
	}

	return 0, rerrors.Wrap(errWait)
}

func (e *Executor) ExecHook(ctx context.Context, hook *velez_api.CronHook) error {
	options := container.ExecOptions{Cmd: hook.GetExec().GetCommand(), AttachStdout: true, AttachStderr: true}

	created, err := e.client.ContainerExecCreate(ctx, hook.GetExec().GetContainerName(), options)
	if err != nil {
		return rerrors.Wrap(err, "error creating cron hook")
	}

	attachOptions := container.ExecAttachOptions{}

	attached, err := e.client.ContainerExecAttach(ctx, created.ID, attachOptions)
	if err != nil {
		return rerrors.Wrap(err, "error starting cron hook")
	}

	_, err = io.Copy(io.Discard, attached.Reader)
	attached.Close()

	if err != nil {
		return rerrors.Wrap(err, "error reading cron hook")
	}

	result, err := e.client.ContainerExecInspect(ctx, created.ID)
	if err != nil {
		return rerrors.Wrap(err, "error inspecting cron hook")
	}

	if result.ExitCode != 0 {
		return rerrors.Wrap(errHookFailed)
	}

	return nil
}

func (e *Executor) remove(id string) {
	ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
	defer cancel()

	options := container.RemoveOptions{Force: true}

	_ = e.client.ContainerRemove(ctx, id, options)
}
