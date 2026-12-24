package cronjobs

import (
	"bytes"
	"context"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"github.com/docker/docker/pkg/stdcopy"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
)

const (
	cleanupTimeout  = 30 * time.Second
	outputTailLines = 20
)

type Executor struct {
	runtimes container_runtime.RuntimeResolver
}

func NewExecutor(runtimes container_runtime.RuntimeResolver) *Executor {
	return &Executor{runtimes: runtimes}
}

func (e *Executor) Run(ctx context.Context, job *velez_api.CronJob, started time.Time) (int32, error) {
	runtime, err := e.runtimes.Runtime(ctx, job.GetEnvironment())
	if err != nil {
		return 0, rerrors.Wrap(err, "error resolving cron environment")
	}

	puller, ok := runtime.(interface {
		PullImageFresh(ctx context.Context, imageName string) error
	})
	if !ok {
		return 0, rerrors.Wrap(errWait, "runtime cannot pull cron image")
	}

	err = puller.PullImageFresh(ctx, job.GetImage())
	if err != nil {
		return 0, rerrors.Wrap(err, "error pulling cron image")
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
	// The certbot image has a certbot entrypoint; DNS hooks need a shell first.
	if job.GetImage() == "certbot/certbot" && job.GetEnv()["VELEZ_DNS_HOOK_ENABLED"] == "1" &&
		len(job.GetCommand()) >= 2 && job.GetCommand()[0] == "/bin/sh" {
		config.Entrypoint = []string{"/bin/sh"}
		config.Cmd = job.GetCommand()[1:]
	}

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

	req := container_runtime.ContainerCreateRequest{
		Config:     &container_runtime.ContainerConfig{Config: config},
		HostConfig: &container_runtime.HostConfig{HostConfig: hostConfig}, ContainerName: name,
	}

	created, err := runtime.ContainerCreate(ctx, req)
	if err != nil {
		return 0, rerrors.Wrap(err, "error creating cron container")
	}
	defer e.remove(runtime, created.ID)

	err = runtime.Start(ctx, created.ID)
	if err != nil {
		return 0, rerrors.Wrap(err, "error starting cron container")
	}

	waiter, ok := runtime.(interface {
		Wait(ctx context.Context, identifier string) (int32, error)
	})
	if !ok {
		return 0, rerrors.Wrap(errWait, "runtime cannot wait for cron container")
	}

	exitCode, err := waiter.Wait(ctx, created.ID)
	if err != nil {
		return 0, rerrors.Wrap(err)
	}

	if exitCode != 0 {
		tail := e.outputTail(runtime, created.ID)

		return exitCode, rerrors.Wrapf(errCronContainerFailed, "exit code %d: %s", exitCode, tail)
	}

	return exitCode, nil
}

func (e *Executor) ExecHook(ctx context.Context, environment string, hook *velez_api.CronHook) error {
	runtime, err := e.runtimes.Runtime(ctx, environment)
	if err != nil {
		return rerrors.Wrap(err, "error resolving cron environment")
	}

	options := container.ExecOptions{Cmd: hook.GetExec().GetCommand(), AttachStdout: true, AttachStderr: true}

	_, code, err := runtime.Exec(ctx, hook.GetExec().GetContainerName(), options)
	if err != nil {
		return rerrors.Wrap(err, "error executing cron hook")
	}

	if code != 0 {
		return rerrors.Wrap(errHookFailed)
	}

	return nil
}

// outputTail returns the last output lines of a finished cron container so a
// failed run carries the actual error instead of a bare exit code.
func (e *Executor) outputTail(runtime container_runtime.ContainerRuntime, id string) string {
	logger, ok := runtime.(interface {
		Logs(ctx context.Context, id string, req container_runtime.LogsRequest) (io.ReadCloser, error)
	})
	if !ok {
		return ""
	}

	ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
	defer cancel()

	stream, err := logger.Logs(ctx, id, container_runtime.LogsRequest{Tail: outputTailLines})
	if err != nil {
		return ""
	}

	defer func() { _ = stream.Close() }()

	var output bytes.Buffer

	// Container logs carry the docker multiplex stream header - demux to plain text.
	_, err = stdcopy.StdCopy(&output, &output, stream)
	if err != nil {
		return ""
	}

	return strings.TrimSpace(output.String())
}

func (e *Executor) remove(runtime container_runtime.ContainerRuntime, id string) {
	ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
	defer cancel()

	_ = runtime.Remove(ctx, id)
}
