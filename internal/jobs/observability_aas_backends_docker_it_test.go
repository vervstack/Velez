//go:build docker_it

package jobs_test

import (
	"context"
	"net"
	"strings"
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/filters"
	"github.com/docker/docker/client"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

func TestObservabilityAAS_BackendsLifecycle_RealDocker(t *testing.T) {
	h := newObsAASHarness(t)
	ctx := t.Context()
	cli := h.cli

	bareLoki1 := "l" + redisRandHex(t, 4)
	lokiSvc1 := labels.LokiNamePrefix + bareLoki1
	bareLoki2 := "lp" + redisRandHex(t, 4)
	lokiSvc2 := labels.LokiNamePrefix + bareLoki2
	bareVM := "vm" + redisRandHex(t, 4)
	vmSvc := labels.VictoriaMetricsNamePrefix + bareVM
	bareTempo := "tp" + redisRandHex(t, 4)
	tempoSvc := labels.TempoNamePrefix + bareTempo

	h.trackServices(lokiSvc1, lokiSvc2, vmSvc, tempoSvc)

	t.Run("Loki default unpublished and label discovery", func(t *testing.T) {
		req := &velez_api.CreateLokiInstance_Request{Name: lokiSvc1}
		before := proto.Clone(req)

		resp, err := h.loki.CreateInstance(ctx, req)
		require.NoError(t, err)
		require.True(t, proto.Equal(before, req), "caller request must not be mutated")
		require.Equal(t, lokiSvc1, resp.GetEntityId())
		require.Equal(t, jobs.CreateLokiInstanceAction, resp.GetAction())

		awaitObsTask(t, ctx, h.jobsEngine, lokiSvc1, jobs.CreateLokiInstanceAction, obsTaskDefaultTimeout)

		list, err := h.loki.ListInstances(ctx)
		require.NoError(t, err)
		require.GreaterOrEqual(t, list.GetTotal(), uint32(1))

		inst := findLokiInstanceByName(list.GetInstances(), lokiSvc1)
		require.NotNil(t, inst)
		require.Equal(t, lokiSvc1, inst.GetServiceName())
		require.Equal(t, bareLoki1, inst.GetDisplayName())
		require.Equal(t, uint32(domain.LokiDefaultPort), inst.GetPort())
		require.Nil(t, inst.ExposedPort, "Loki nil is_port_published defaults to unpublished")
		require.Equal(t, "running", inst.GetStatus())
		require.NotNil(t, inst.GetCreatedAt())

		info, err := cli.ContainerInspect(ctx, obsRootContainerID(t, ctx, cli, lokiSvc1))
		require.NoError(t, err)
		require.Equal(t, lokiSvc1, info.Config.Labels[labels.VervServiceLabel])
		require.NotEmpty(t, info.Config.Labels[labels.LokiInstanceLabel])
		require.Equal(t, container.Healthy, info.State.Health.Status)

		creds, err := h.loki.GetInstanceCredentials(ctx, bareLoki1)
		require.NoError(t, err)
		require.Contains(t, creds.GetInternalEndpoint(), "http://")
		require.True(t, strings.HasPrefix(creds.GetInternalEndpoint(), "http://"))
		require.Nil(t, creds.ExternalEndpoint, "unpublished Loki has no external endpoint")

		_, err = h.loki.CreateInstance(ctx, &velez_api.CreateLokiInstance_Request{Name: bareLoki1})
		require.ErrorIs(t, err, user_errors.ErrObservabilityInstanceAlreadyExists)
	})

	t.Run("Loki explicit published true exposes ready HTTP URL", func(t *testing.T) {
		pubTrue := true
		req := &velez_api.CreateLokiInstance_Request{Name: bareLoki2, IsPortPublished: &pubTrue}

		resp, err := h.loki.CreateInstance(ctx, req)
		require.NoError(t, err)
		require.Equal(t, lokiSvc2, resp.GetEntityId())
		require.Equal(t, bareLoki2, req.GetName())

		awaitObsTask(t, ctx, h.jobsEngine, lokiSvc2, jobs.CreateLokiInstanceAction, obsTaskDefaultTimeout)

		list, err := h.loki.ListInstances(ctx)
		require.NoError(t, err)

		inst := findLokiInstanceByName(list.GetInstances(), lokiSvc2)
		require.NotNil(t, inst)
		require.NotNil(t, inst.ExposedPort)
		require.NotZero(t, inst.GetExposedPort())

		creds, err := h.loki.GetInstanceCredentials(ctx, lokiSvc2)
		require.NoError(t, err)
		require.NotNil(t, creds.ExternalEndpoint)

		externalURL := creds.GetExternalEndpoint()
		require.True(t, strings.HasPrefix(externalURL, "http://"))

		code, _, err := obsHTTPGetAuth(ctx, externalURL, "/ready", "", "")
		require.NoError(t, err)
		require.Equal(t, 200, code)
	})

	t.Run("VictoriaMetrics unpublished defaults and health endpoints", func(t *testing.T) {
		resp, err := h.vm.CreateInstance(ctx, &velez_api.CreateVictoriaMetricsInstance_Request{Name: bareVM})
		require.NoError(t, err)
		require.Equal(t, vmSvc, resp.GetEntityId())

		awaitObsTask(t, ctx, h.jobsEngine, vmSvc, jobs.CreateVictoriaMetricsInstanceAction, obsTaskDefaultTimeout)

		list, err := h.vm.ListInstances(ctx)
		require.NoError(t, err)

		inst := findVMInstanceByName(list.GetInstances(), vmSvc)
		require.NotNil(t, inst)
		require.Equal(t, bareVM, inst.GetDisplayName())
		require.Equal(t, uint32(domain.VictoriaMetricsDefaultPort), inst.GetPort())
		require.Nil(t, inst.ExposedPort, "VM nil is_port_published defaults to unpublished")

		cid := obsRootContainerID(t, ctx, cli, vmSvc)
		healthOut, code := execInObsContainer(t, ctx, cli, cid, []string{
			obsWgetBin, "-q", "-O", "-", "http://127.0.0.1:8428/health",
		})
		require.Equal(t, 0, code, "wget /health failed: %s", healthOut)
		require.Contains(t, healthOut, "OK")

		_, readyCode := execInObsContainer(t, ctx, cli, cid, []string{
			obsWgetBin, "-q", "-O", obsDevNull, "http://127.0.0.1:8428/ready",
		})
		require.Equal(t, 0, readyCode, "VM /ready must respond on 8428")

		creds, err := h.vm.GetInstanceCredentials(ctx, bareVM)
		require.NoError(t, err)
		require.True(t, strings.HasPrefix(creds.GetInternalEndpoint(), "http://"))
		require.Nil(t, creds.ExternalEndpoint)
	})

	t.Run("Tempo unpublished defaults and OTLP ports listening", func(t *testing.T) {
		resp, err := h.tempo.CreateInstance(ctx, &velez_api.CreateTempoInstance_Request{Name: bareTempo})
		require.NoError(t, err)
		require.Equal(t, tempoSvc, resp.GetEntityId())

		awaitObsTask(t, ctx, h.jobsEngine, tempoSvc, jobs.CreateTempoInstanceAction, obsTaskDefaultTimeout)

		list, err := h.tempo.ListInstances(ctx)
		require.NoError(t, err)

		inst := findTempoInstanceByName(list.GetInstances(), tempoSvc)
		require.NotNil(t, inst)
		require.Equal(t, uint32(domain.TempoDefaultPort), inst.GetPort())
		require.Nil(t, inst.ExposedPort)

		cid := obsRootContainerID(t, ctx, cli, tempoSvc)
		_, grpcCode := execInObsContainer(t, ctx, cli, cid, []string{"nc", "-z", obsLoopback, "4317"})
		require.Equal(t, 0, grpcCode, "Tempo OTLP gRPC 4317 must be listening")

		_, httpCode := execInObsContainer(t, ctx, cli, cid, []string{"nc", "-z", obsLoopback, "4318"})
		require.Equal(t, 0, httpCode, "Tempo OTLP HTTP 4318 must be listening")

		_, readyCode := execInObsContainer(t, ctx, cli, cid, []string{
			obsWgetBin, "-q", "-O", obsDevNull, "http://127.0.0.1:3200/ready",
		})
		require.Equal(t, 0, readyCode, "Tempo /ready must return 200")

		creds, err := h.tempo.GetInstanceCredentials(ctx, bareTempo)
		require.NoError(t, err)
		require.True(t, strings.HasPrefix(creds.GetInternalEndpoint(), "http://"))
		require.Equal(t, "4317", portSuffixOf(creds.GetOtlpGrpcEndpoint()))
		require.True(t, strings.HasPrefix(creds.GetOtlpHttpEndpoint(), "http://"))
		require.True(t, strings.HasSuffix(creds.GetOtlpHttpEndpoint(), ":4318"))
		require.Nil(t, creds.ExternalEndpoint)
	})

	t.Run("Drop all four backend types cleanly removes containers volumes and state", func(t *testing.T) {
		dropLoki2, err := h.loki.DropInstance(ctx, lokiSvc2)
		require.NoError(t, err)
		require.Equal(t, jobs.DropLokiInstanceAction, dropLoki2.GetAction())
		awaitObsTask(t, ctx, h.jobsEngine, lokiSvc2, jobs.DropLokiInstanceAction, obsTaskDefaultTimeout)
		assertObsContainerAndVolumeGone(t, ctx, cli, lokiSvc2)

		_, err = h.loki.GetInstanceCredentials(ctx, lokiSvc2)
		require.ErrorIs(t, err, user_errors.ErrObservabilityInstanceNotFound)

		dropLoki1, err := h.loki.DropInstance(ctx, bareLoki1)
		require.NoError(t, err)
		awaitObsTask(t, ctx, h.jobsEngine, dropLoki1.GetEntityId(), dropLoki1.GetAction(), obsTaskDefaultTimeout)
		assertObsContainerAndVolumeGone(t, ctx, cli, lokiSvc1)

		dropVM, err := h.vm.DropInstance(ctx, bareVM)
		require.NoError(t, err)
		awaitObsTask(
			t, ctx, h.jobsEngine, dropVM.GetEntityId(), jobs.DropVictoriaMetricsInstanceAction, obsTaskDefaultTimeout,
		)
		assertObsContainerAndVolumeGone(t, ctx, cli, vmSvc)

		dropTempo, err := h.tempo.DropInstance(ctx, bareTempo)
		require.NoError(t, err)
		awaitObsTask(t, ctx, h.jobsEngine, dropTempo.GetEntityId(), jobs.DropTempoInstanceAction, obsTaskDefaultTimeout)
		assertObsContainerAndVolumeGone(t, ctx, cli, tempoSvc)

		_, err = h.loki.DropInstance(ctx, "nonexistent-"+bareLoki1)
		require.ErrorIs(t, err, user_errors.ErrObservabilityInstanceNotFound)
	})
}

func assertObsContainerAndVolumeGone(t *testing.T, ctx context.Context, cli client.APIClient, serviceName string) {
	t.Helper()

	f := filters.NewArgs(filters.Arg("label", labels.VervServiceLabel+"="+serviceName))
	containers, err := cli.ContainerList(ctx, container.ListOptions{All: true, Filters: f})
	require.NoError(t, err)

	for _, c := range containers {
		require.NotEqual(t, serviceName, c.Labels[labels.VervServiceLabel], "container must be removed after drop")
	}

	_, volErr := cli.VolumeInspect(ctx, serviceName+"-data")
	require.Error(t, volErr, "data volume must be removed after drop")
}

func findLokiInstanceByName(in []*velez_api.LokiInstance, name string) *velez_api.LokiInstance {
	for _, item := range in {
		if item.GetName() == name {
			return item
		}
	}

	return nil
}

func findVMInstanceByName(in []*velez_api.VictoriaMetricsInstance, name string) *velez_api.VictoriaMetricsInstance {
	for _, item := range in {
		if item.GetName() == name {
			return item
		}
	}

	return nil
}

func findTempoInstanceByName(in []*velez_api.TempoInstance, name string) *velez_api.TempoInstance {
	for _, item := range in {
		if item.GetName() == name {
			return item
		}
	}

	return nil
}

func portSuffixOf(hostPort string) string {
	_, port, err := net.SplitHostPort(hostPort)
	if err != nil {
		return ""
	}

	return port
}
