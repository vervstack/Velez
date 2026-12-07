//go:build e2e_full

package e2e

import (
	"context"
	"testing"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain/labels"
)

const (
	cronTestImage = "alpine:3.24.2"
)

func cronTestCreate(t *testing.T, client velez_api.CronAPIClient, job *velez_api.CronJob) {
	t.Helper()

	req := &velez_api.CreateCronJob_Request{CronJob: job}
	_, err := client.CreateCronJob(t.Context(), req)
	require.NoError(t, err)
}

func cronTestGet(t *testing.T, client velez_api.CronAPIClient, job *velez_api.CronJob) *velez_api.GetCronJob_Response {
	t.Helper()

	req := &velez_api.GetCronJob_Request{ServiceName: job.GetServiceName(), Environment: job.GetEnvironment(), Name: job.GetName()}
	resp, err := client.GetCronJob(t.Context(), req)
	require.NoError(t, err)

	return resp
}

func cronTestJob(t *testing.T, name string, command []string) *velez_api.CronJob {
	t.Helper()

	return &velez_api.CronJob{
		Name:        name,
		ServiceName: GetServiceName(t),
		Environment: "PROD",
		Schedule:    "* * * * *",
		Image:       cronTestImage,
		Command:     command,
	}
}

func Test_CronsScheduledRunsAndHook(t *testing.T) {
	t.Parallel()

	suffix := dockerSafeToken(t.Name())
	env := Planes[0].NewEnvironment(t, WithContainerSuffix(suffix))
	client := velez_api.NewCronAPIClient(env.grpcConn)
	dockerClient := env.DockerClient()
	ensureImagePresent(t, dockerClient, cronTestImage)

	targetName := "cron-hook-" + suffix
	config := &container.Config{
		Image: cronTestImage, Cmd: []string{publishingFixtureEntryPoint, "300"},
		Labels: map[string]string{labels.SuffixLabel: suffix},
	}
	target, err := dockerClient.ContainerCreate(t.Context(), config, nil, nil, nil, targetName)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = dockerClient.ContainerRemove(context.Background(), target.ID, container.RemoveOptions{Force: true})
	})

	err = dockerClient.ContainerStart(t.Context(), target.ID, container.StartOptions{})
	require.NoError(t, err)

	success := cronTestJob(t, "success", []string{labelValueTrue})

	success.OnSuccess = []*velez_api.CronHook{{Exec: &velez_api.CronExec{
		ContainerName: targetName,
		Command:       []string{"sh", "-c", "echo done > /tmp/cron-hook"},
	}}}
	failure := cronTestJob(t, "failure", []string{"false"})
	cronTestCreate(t, client, success)
	cronTestCreate(t, client, failure)

	require.Eventually(t, func() bool {
		result := cronTestGet(t, client, success)

		return result.GetCronJob().GetLastRun().GetStatus() == "ok"
	}, 2*time.Minute, time.Second)
	require.Eventually(t, func() bool {
		result := cronTestGet(t, client, failure)

		return result.GetCronJob().GetLastRun().GetStatus() == "failed"
	}, 2*time.Minute, time.Second)
	require.Eventually(t, func() bool {
		exitCode, output := networkApiExec(t, env, target.ID, "cat", "/tmp/cron-hook")

		return exitCode == 0 && output == "done\n"
	}, 10*time.Second, time.Second)

	failed := cronTestGet(t, client, failure)
	require.Len(t, failed.GetRuns(), 1)
	require.Equal(t, int32(1), failed.GetRuns()[0].GetExitCode())

	restarted := restartedContainerEnvironment(t, env)
	restartedClient := velez_api.NewCronAPIClient(restarted.grpcConn)
	restored := cronTestGet(t, restartedClient, success)
	require.Equal(t, success.GetName(), restored.GetCronJob().GetName())
	require.NotEmpty(t, restored.GetRuns())
}

func Test_CronsClusterExecution(t *testing.T) {
	t.Parallel()

	suffix := dockerSafeToken(t.Name())
	env, _ := enableStatefullPgUnderDind(t, Planes[1], suffix)
	client := velez_api.NewCronAPIClient(env.grpcConn)
	job := cronTestJob(t, "cluster", []string{labelValueTrue})
	cronTestCreate(t, client, job)

	req := &velez_api.ListCronJobs_Request{ServiceName: job.GetServiceName(), Environment: job.GetEnvironment()}
	listed, err := client.ListCronJobs(t.Context(), req)
	require.NoError(t, err)
	require.Len(t, listed.GetCronJobs(), 1)
	require.Equal(t, job.GetName(), listed.GetCronJobs()[0].GetName())

	require.Eventually(t, func() bool {
		result := cronTestGet(t, client, job)
		return result.GetCronJob().GetLastRun().GetStatus() == "ok"
	}, 2*time.Minute, time.Second)
}
