//go:build docker_it

package jobs_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/filters"
	"github.com/docker/docker/api/types/mount"
	"github.com/docker/docker/client"
	"github.com/docker/docker/pkg/stdcopy"
	"github.com/stretchr/testify/require"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/clients/node_clients"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/clients/node_clients/docker/dockerutils"
	"go.vervstack.ru/Velez/internal/clients/node_clients/local_state"
	"go.vervstack.ru/Velez/internal/clients/node_clients/ports"
	"go.vervstack.ru/Velez/internal/cluster/env"
	"go.vervstack.ru/Velez/internal/cluster/verv_closed_network"
	"go.vervstack.ru/Velez/internal/config"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/service/service_manager/address_book"
	"go.vervstack.ru/Velez/internal/service/service_manager/configresolver"
	"go.vervstack.ru/Velez/internal/service/service_manager/configurator"
	"go.vervstack.ru/Velez/internal/service/service_manager/container_manager"
	"go.vervstack.ru/Velez/internal/service/service_manager/observabilityaas"
	"go.vervstack.ru/Velez/internal/service/service_manager/provisioning"
	"go.vervstack.ru/Velez/internal/service/service_manager/verv_services"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon"
	"go.vervstack.ru/Velez/internal/storage"
	"go.vervstack.ru/Velez/internal/storage/local_storage"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/tasks_queries"
	"go.vervstack.ru/Velez/internal/workers"
	"go.vervstack.ru/Velez/tests/test_helper"
	makoshbe "go.vervstack.ru/makosh/pkg/makosh_be"
	"google.golang.org/grpc"
)

const (
	obsFixtureRunLabel    = "velez.test.obs-it.run"
	obsTaskDefaultTimeout = 4 * time.Minute
	obsTaskStackTimeout   = 7 * time.Minute
	obsExecHTTPTimeout    = 15 * time.Second
	obsLoopback           = "127.0.0.1"
	obsWgetBin            = "wget"
	obsDevNull            = "/dev/null"
)

type obsItAddresses struct {
	redisItAddresses
}

func (obsItAddresses) ListEndpoints(
	_ context.Context, _ *makoshbe.ListEndpoints_Request, _ ...grpc.CallOption,
) (*makoshbe.ListEndpoints_Response, error) {
	out := &makoshbe.ListEndpoints_Response{}

	return out, nil
}

type obsAASHarness struct {
	cli            client.APIClient
	realDocker     node_clients.Docker
	localStg       storage.Storage
	cfg            config.Config
	stateManager   node_clients.StateManager
	jobsEngine     jobs.Engine
	vervServices   service.VervServicesService
	runtimes       container_runtime.RuntimeResolver
	grafana        *observabilityaas.GrafanaService
	loki           *observabilityaas.LokiService
	vm             *observabilityaas.VictoriaMetricsService
	tempo          *observabilityaas.TempoService
	runID          string
	trackedService map[string]struct{}
}

func newObsAASHarness(t *testing.T) *obsAASHarness {
	t.Helper()

	ctx := context.Background()
	cli := test_helper.NewRealDockerAPI(t)
	realDocker := test_helper.NewRealDocker(t)

	err := dockerutils.CreateNetwork(ctx, cli, env.VervNetwork)
	require.NoError(t, err)

	availablePorts := probeFreeHostPorts(t)
	occupiedPorts, err := realDocker.ListOccupiedPorts(ctx)
	require.NoError(t, err)

	pm := ports.NewPortManager(availablePorts, occupiedPorts)

	cfg := config.Config{}

	cfg.Environment.LocalStatePath = t.TempDir() + "/velez-local-state.json"
	cfg.Environment.ContainerSuffix = ""
	cfg.Environment.AvailablePorts = availablePorts

	stateManager := local_state.NewSecurityManager(cfg)

	err = stateManager.Start()
	require.NoError(t, err)

	localStg := local_storage.New(realDocker, stateManager, cfg)
	stgContainer := storage.NewStorageContainer(localStg)
	secretsStore := secrets.New(stgContainer)

	runtimes := container_runtime.NewResolver(cli, realDocker.Host(), nil, localStg,
		container_runtime.WithDefaultSuffix(""))

	nodeClients := &redisItNodeClients{
		docker: realDocker, pm: pm, pmc: ports.NewContainer(pm), stateManager: stateManager,
	}
	containerSvc := container_manager.New(nodeClients, runtimes, localStg, nil, nil, 0)
	containerSvc.SetVervonomiconStorage(stgContainer)

	clusters := &redisItClusters{
		state:     redisItStateContainer{Storage: localStg},
		matreshka: redisItMatreshka{},
		vcn:       &verv_closed_network.DisabledVcnImpl{},
		addresses: obsItAddresses{},
	}

	configSvc, err := configurator.New(clusters)
	require.NoError(t, err)

	addressBook := address_book.New(runtimes, localStg, realDocker, clusters.Vpn(), clusters.Addresses())
	vervSource := vervonomicon.NewImageSource(nodeClients, runtimes)
	vervServices := verv_services.New(localStg, containerSvc, realDocker, runtimes, vervSource, configSvc, addressBook)
	configResolver := configresolver.New(configSvc, clusters, runtimes)

	jobsEngine := jobs.NewEngine(localStg.Tasks(), localStg.Jobs())
	provService := provisioning.New(jobsEngine)

	jobsDeps := jobs.ObservabilityAASJobsDeps{
		Nodes:           nodeClients,
		Storage:         localStg,
		Secrets:         secretsStore,
		VervServices:    vervServices,
		ConfigResolver:  configResolver,
		Engine:          jobsEngine,
		RuntimeResolver: runtimes,
		AddressBook:     addressBook,
		Provisioning:    provService,
	}

	registry := jobs.NewRegistry()
	upgrade := jobs.NewUpgradeSmerdHandler(nodeClients, containerSvc, configSvc, runtimes, addressBook)
	registry.Register(jobs.NewCreateSmerdHandler(nodeClients, configSvc, runtimes, addressBook))
	registry.Register(upgrade)
	registry.Register(jobs.NewSyncVervonomiconHandler(stgContainer, runtimes, upgrade))
	registry.Register(jobs.NewCopyToVolumeHandler(nodeClients, runtimes))
	registry.Register(jobs.NewCreateGrafanaInstanceHandler(jobsDeps))
	registry.Register(jobs.NewDropGrafanaInstanceHandler(jobsDeps))
	registry.Register(jobs.NewCreateLokiInstanceHandler(jobsDeps))
	registry.Register(jobs.NewDropLokiInstanceHandler(jobsDeps))
	registry.Register(jobs.NewCreateVictoriaMetricsInstanceHandler(jobsDeps))
	registry.Register(jobs.NewDropVictoriaMetricsInstanceHandler(jobsDeps))
	registry.Register(jobs.NewCreateTempoInstanceHandler(jobsDeps))
	registry.Register(jobs.NewDropTempoInstanceHandler(jobsDeps))
	jobsEngine.SetRegistry(registry)

	aasDeps := observabilityaas.Deps{
		Storage:         localStg,
		VervServices:    vervServices,
		Secrets:         secretsStore,
		JobsEngine:      jobsEngine,
		RuntimeResolver: runtimes,
		Docker:          realDocker,
		Provisioning:    provService,
		AddressBook:     addressBook,
		ConfigResolver:  configResolver,
	}

	taskWorker := jobs.NewTaskWorker(
		localStg.Tasks(), localStg.Jobs(), registry, "obs-it-worker", 100*time.Millisecond, 6,
	)
	taskWorker.SetDrainTimeout(15 * time.Second)

	runCtx, cancelRun := context.WithCancel(context.Background())
	go taskWorker.Start(runCtx)

	deployServices := newRedisItServices(
		containerSvc, vervServices, configSvc, stgContainer, secretsStore, realDocker, nil,
	)
	deployWatcher := workers.NewDeployWatcher(deployServices, jobsEngine, clusters, runtimes, 200*time.Millisecond)

	go deployWatcher.Start(runCtx)

	h := &obsAASHarness{
		vervServices: vervServices, runtimes: runtimes,
		cli: cli, realDocker: realDocker, localStg: localStg,
		cfg: cfg, stateManager: stateManager, jobsEngine: jobsEngine,
		grafana: observabilityaas.NewGrafana(aasDeps),
		loki:    observabilityaas.NewLoki(aasDeps),
		vm:      observabilityaas.NewVictoriaMetrics(aasDeps),
		tempo:   observabilityaas.NewTempo(aasDeps),
		runID:   redisRandHex(t, 6), trackedService: make(map[string]struct{}),
	}

	t.Cleanup(func() {
		time.Sleep(1500 * time.Millisecond)
		cancelRun()

		_ = taskWorker.Stop()
		_ = deployWatcher.Stop()
		_ = stateManager.Stop()

		h.cleanTrackedResources()
	})

	return h
}

func (h *obsAASHarness) trackServices(names ...string) {
	for _, name := range names {
		h.trackedService[name] = struct{}{}
	}
}

func (h *obsAASHarness) cleanTrackedResources() {
	ctx := context.Background()

	f := filters.NewArgs(filters.Arg("label", obsFixtureRunLabel+"="+h.runID))

	fixtures, err := h.cli.ContainerList(ctx, container.ListOptions{All: true, Filters: f})
	if err == nil {
		for _, c := range fixtures {
			_ = h.cli.ContainerRemove(ctx, c.ID, container.RemoveOptions{Force: true})
		}
	}

	volumes := make(map[string]struct{})

	for name := range h.trackedService {
		fName := filters.NewArgs(filters.Arg("label", labels.VervServiceLabel+"="+name))

		containers, listErr := h.cli.ContainerList(ctx, container.ListOptions{All: true, Filters: fName})
		if listErr != nil {
			continue
		}

		for _, c := range containers {
			if c.Labels[labels.VervServiceLabel] != name {
				continue
			}

			info, inspectErr := h.cli.ContainerInspect(ctx, c.ID)
			if inspectErr == nil {
				for _, m := range info.Mounts {
					if m.Type == mount.TypeVolume && m.Name != "" {
						volumes[m.Name] = struct{}{}
					}
				}
			}

			_ = h.cli.ContainerRemove(ctx, c.ID, container.RemoveOptions{Force: true})
		}

		for _, suffix := range []string{"-data", "-dashboards", "_data"} {
			volumes[name+suffix] = struct{}{}
		}
	}

	for vol := range volumes {
		_ = h.cli.VolumeRemove(ctx, vol, true)
	}
}

func awaitObsTask(
	t *testing.T, ctx context.Context, engine jobs.Engine, entityID, action string, timeout time.Duration,
) {
	t.Helper()

	waitCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()

	for {
		res, err := engine.Latest(waitCtx, entityID, action)
		require.NoError(t, err)

		if res.Valid {
			if res.V.Status == tasks_queries.VelezTaskStatusDONE {
				return
			}

			if res.V.Status == tasks_queries.VelezTaskStatusFAILED {
				require.FailNow(t, "observability task FAILED", "entity=%s action=%s err=%s", entityID, action, res.V.Error.String)
			}
		}

		select {
		case <-waitCtx.Done():
			require.FailNow(t, "timed out waiting for observability task", "entity=%s action=%s", entityID, action)
		case <-ticker.C:
		}
	}
}

func execInObsContainer(
	t *testing.T, ctx context.Context, cli client.APIClient, id string, cmd []string,
) (string, int) {
	t.Helper()

	execResp, err := cli.ContainerExecCreate(ctx, id, container.ExecOptions{
		AttachStdout: true, AttachStderr: true, Cmd: cmd,
	})
	require.NoError(t, err)

	attach, err := cli.ContainerExecAttach(ctx, execResp.ID, container.ExecAttachOptions{})
	require.NoError(t, err)

	defer attach.Close()

	var stdout, stderr bytes.Buffer

	_, err = stdcopy.StdCopy(&stdout, &stderr, attach.Reader)
	require.NoError(t, err)

	insp, err := cli.ContainerExecInspect(ctx, execResp.ID)
	require.NoError(t, err)

	return stdout.String() + stderr.String(), insp.ExitCode
}

func obsRootContainerID(t *testing.T, ctx context.Context, cli client.APIClient, serviceName string) string {
	t.Helper()

	f := filters.NewArgs(filters.Arg("label", labels.VervServiceLabel+"="+serviceName))
	list, err := cli.ContainerList(ctx, container.ListOptions{All: true, Filters: f})
	require.NoError(t, err)

	ids := make([]string, 0, 1)

	for _, c := range list {
		if c.Labels[labels.VervServiceLabel] != serviceName || c.Labels[labels.Sidecar] == "true" {
			continue
		}

		ids = append(ids, c.ID)
	}

	require.NotEmpty(t, ids, "expected container with exact VervService label %s", serviceName)

	return ids[0]
}

func obsVolumeExists(ctx context.Context, cli client.APIClient, name string) bool {
	vol, err := cli.VolumeInspect(ctx, name)
	if err != nil {
		return false
	}

	return vol.Name == name
}

func obsHTTPGetAuth(
	ctx context.Context, baseURL, path, user, password string,
) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(baseURL, "/")+path, nil)
	if err != nil {
		return 0, nil, rerrors.Wrap(err)
	}

	if user != "" {
		req.SetBasicAuth(user, password)
	}

	clientHTTP := &http.Client{Timeout: obsExecHTTPTimeout}

	resp, err := clientHTTP.Do(req)
	if err != nil {
		return 0, nil, rerrors.Wrap(err)
	}

	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 8*1024*1024))
	if err != nil {
		return resp.StatusCode, nil, rerrors.Wrap(err)
	}

	return resp.StatusCode, body, nil
}

func obsHasEnv(envVars []string, key, want string) bool {
	prefix := key + "="
	for _, kv := range envVars {
		if strings.HasPrefix(kv, prefix) && strings.TrimPrefix(kv, prefix) == want {
			return true
		}
	}

	return false
}
