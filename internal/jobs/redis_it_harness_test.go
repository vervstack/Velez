//go:build docker_it
// +build docker_it

package jobs_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/volume"
	"github.com/docker/docker/client"
	"github.com/stretchr/testify/require"
	"go.redsock.ru/rerrors"
	makoshbe "go.vervstack.ru/makosh/pkg/makosh_be"
	"google.golang.org/grpc"

	"go.vervstack.ru/Velez/internal/api/clients/matreshka/pkg/matreshka_api"
	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/cluster_clients"
	"go.vervstack.ru/Velez/internal/clients/node_clients"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/clients/node_clients/docker/dockerutils"
	"go.vervstack.ru/Velez/internal/clients/node_clients/local_state"
	"go.vervstack.ru/Velez/internal/clients/node_clients/ports"
	"go.vervstack.ru/Velez/internal/clients/node_clients/transfer_io"
	"go.vervstack.ru/Velez/internal/cluster/env"
	"go.vervstack.ru/Velez/internal/cluster/verv_closed_network"
	"go.vervstack.ru/Velez/internal/config"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/service/service_manager/address_book"
	"go.vervstack.ru/Velez/internal/service/service_manager/configresolver"
	"go.vervstack.ru/Velez/internal/service/service_manager/configurator"
	"go.vervstack.ru/Velez/internal/service/service_manager/container_manager"
	"go.vervstack.ru/Velez/internal/service/service_manager/provisioning"
	"go.vervstack.ru/Velez/internal/service/service_manager/redisaas"
	"go.vervstack.ru/Velez/internal/service/service_manager/verv_services"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
	"go.vervstack.ru/Velez/internal/storage/environments"
	"go.vervstack.ru/Velez/internal/storage/local_storage"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/tasks_queries"
	"go.vervstack.ru/Velez/internal/transport/velez_api_impl"
	"go.vervstack.ru/Velez/internal/workers"
	"go.vervstack.ru/Velez/tests/test_helper"
)

type redisItNodeClients struct {
	docker       node_clients.Docker
	pm           ports.PortManager
	pmc          *ports.Container
	stateManager node_clients.StateManager
}

func (n *redisItNodeClients) Docker() node_clients.Docker                   { return n.docker }
func (n *redisItNodeClients) PortManager() ports.PortManager                { return n.pm }
func (n *redisItNodeClients) PortManagerContainer() *ports.Container        { return n.pmc }
func (n *redisItNodeClients) LocalStateManager() node_clients.StateManager  { return n.stateManager }
func (n *redisItNodeClients) HardwareManager() node_clients.HardwareManager { return nil }
func (n *redisItNodeClients) TransferIO() transfer_io.TransferIO            { return nil }

type redisItStateContainer struct {
	storage.Storage
}

func (s redisItStateContainer) Set(cluster_clients.ClusterStateManager) {}
func (s redisItStateContainer) IsClusterMode() bool                     { return false }

type redisItMatreshka struct {
	cluster_clients.Configurator
}

func (m redisItMatreshka) GetConfigNodes(
	context.Context, *matreshka_api.GetConfigNode_Request, ...grpc.CallOption,
) (*matreshka_api.GetConfigNode_Response, error) {
	return nil, rerrors.Wrap(user_errors.ErrServiceIsDisabled)
}

func (m redisItMatreshka) DeleteConfig(
	context.Context, *matreshka_api.DeleteConfig_Request, ...grpc.CallOption,
) (*matreshka_api.DeleteConfig_Response, error) {
	return nil, rerrors.Wrap(user_errors.ErrServiceIsDisabled)
}

type redisItAddresses struct {
	cluster_clients.AddressRegistry
}

func (a redisItAddresses) UpsertEndpoints(
	context.Context, *makoshbe.UpsertEndpoints_Request, ...grpc.CallOption,
) (*makoshbe.UpsertEndpoints_Response, error) {
	out := &makoshbe.UpsertEndpoints_Response{}

	return out, nil
}

func (a redisItAddresses) DeleteEndpoints(
	context.Context, *makoshbe.DeleteEndpoints_Request, ...grpc.CallOption,
) (*makoshbe.DeleteEndpoints_Response, error) {
	out := &makoshbe.DeleteEndpoints_Response{}

	return out, nil
}

type redisItClusters struct {
	state     cluster_clients.ClusterStateManagerContainer
	matreshka cluster_clients.Configurator
	vcn       cluster_clients.VervClosedNetworkClient
	addresses cluster_clients.AddressRegistry
}

func (c *redisItClusters) Configurator() cluster_clients.Configurator   { return c.matreshka }
func (c *redisItClusters) Vpn() cluster_clients.VervClosedNetworkClient { return c.vcn }
func (c *redisItClusters) ServiceDiscovery() cluster_clients.ServiceDiscovery {
	return c.addresses
}
func (c *redisItClusters) Addresses() cluster_clients.AddressRegistry { return c.addresses }
func (c *redisItClusters) StateManager() cluster_clients.ClusterStateManagerContainer {
	return c.state
}

type redisItServices struct {
	service.Services

	smerds  service.ContainerService
	verv    service.VervServicesService
	cfg     service.ConfigurationService
	stg     *storage.Container
	secrets secrets.Store
	docker  node_clients.Docker
	redis   service.RedisService
}

func (s *redisItServices) SmerdManager() service.ContainerService    { return s.smerds }
func (s *redisItServices) VervServices() service.VervServicesService { return s.verv }
func (s *redisItServices) ConfigurationService() service.ConfigurationService {
	return s.cfg
}
func (s *redisItServices) StorageContainer() *storage.Container { return s.stg }
func (s *redisItServices) Secrets() secrets.Store               { return s.secrets }
func (s *redisItServices) Docker() node_clients.Docker          { return s.docker }
func (s *redisItServices) Redis() service.RedisService          { return s.redis }
func (s *redisItServices) ImageVersions() service.ImageVersionsService {
	return nil
}

type redisItHarness struct {
	cli          client.APIClient
	realDocker   node_clients.Docker
	cfg          config.Config
	secrets      secrets.Store
	runtimes     container_runtime.RuntimeResolver
	vervServices service.VervServicesService
	containerSvc service.ContainerService
	jobsEngine   jobs.Engine
	redis        *redisaas.Service
	velezImpl    *velez_api_impl.Impl
	serviceNames []string
}

func (h *redisItHarness) trackService(names ...string) {
	h.serviceNames = append(h.serviceNames, names...)
}

func newRedisItHarness(t *testing.T) *redisItHarness {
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

	cfg.Environment.LocalStatePath = filepath.Join(t.TempDir(), "velez-local-state.json")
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
		addresses: redisItAddresses{},
	}

	configSvc, err := configurator.New(clusters)
	require.NoError(t, err)

	addressBook := address_book.New(runtimes, localStg, realDocker, clusters.Vpn(), clusters.Addresses())
	vervSource := vervonomicon.NewImageSource(nodeClients, runtimes)
	vervServices := verv_services.New(localStg, containerSvc, realDocker, runtimes, vervSource, configSvc, addressBook)

	configResolver := configresolver.New(configSvc, clusters, runtimes)
	jobsEngine := jobs.NewEngine(localStg.Tasks(), localStg.Jobs())

	registry := jobs.NewRegistry()
	upgrade := jobs.NewUpgradeSmerdHandler(nodeClients, containerSvc, configSvc, runtimes, addressBook)
	registry.Register(jobs.NewCreateSmerdHandler(nodeClients, configSvc, runtimes, addressBook))
	registry.Register(upgrade)
	registry.Register(jobs.NewSyncVervonomiconHandler(stgContainer, runtimes, upgrade))
	registry.Register(jobs.NewCreateRedisInstanceHandler(
		nodeClients, localStg, secretsStore, vervServices, jobsEngine, runtimes, addressBook,
	))
	registry.Register(jobs.NewAddRedisNodeHandler(
		nodeClients, localStg, secretsStore, vervServices, jobsEngine, runtimes, addressBook,
	))
	registry.Register(jobs.NewDropRedisInstanceHandler(
		localStg, secretsStore, vervServices, configResolver, runtimes, addressBook,
	))
	registry.Register(jobs.NewRegisterContainerHandler(
		localStg, jobsEngine, runtimes, secretsStore, addressBook,
	))
	jobsEngine.SetRegistry(registry)

	h := &redisItHarness{
		cli: cli, realDocker: realDocker, cfg: cfg,
		secrets: secretsStore, runtimes: runtimes,
		vervServices: vervServices, containerSvc: containerSvc, jobsEngine: jobsEngine,
	}

	h.redis = redisaas.New(
		localStg, vervServices, secretsStore, jobsEngine, runtimes, realDocker, provisioning.New(jobsEngine), clusters.Vpn(),
	)

	taskWorker := jobs.NewTaskWorker(
		localStg.Tasks(), localStg.Jobs(), registry, "redis-it-worker", 100*time.Millisecond, 6,
	)
	taskWorker.SetDrainTimeout(15 * time.Second)

	runCtx, cancelRun := context.WithCancel(context.Background())
	go taskWorker.Start(runCtx)

	deployServices := newRedisItServices(
		containerSvc, vervServices, configSvc, stgContainer, secretsStore, realDocker, h.redis,
	)
	deployWatcher := workers.NewDeployWatcher(deployServices, jobsEngine, clusters, runtimes, 200*time.Millisecond)

	go deployWatcher.Start(runCtx)

	h.velezImpl = velez_api_impl.NewImpl(cfg, deployServices, jobsEngine, runtimes, pm)

	t.Cleanup(func() {
		cancelRun()

		_ = taskWorker.Stop()
		_ = deployWatcher.Stop()
		_ = stateManager.Stop()

		cleanRedisItResources(t, cli, h.serviceNames)
	})

	return h
}

func newRedisItServices(
	cm service.ContainerService, verv service.VervServicesService, cfg service.ConfigurationService,
	stg *storage.Container, sec secrets.Store, d node_clients.Docker, redisSvc service.RedisService,
) *redisItServices {
	return &redisItServices{smerds: cm, verv: verv, cfg: cfg, stg: stg, secrets: sec, docker: d, redis: redisSvc}
}

func redisRandHex(t *testing.T, n int) string {
	t.Helper()

	b := make([]byte, n)
	_, err := rand.Read(b)
	require.NoError(t, err)

	return hex.EncodeToString(b)
}

func probeFreeHostPorts(t *testing.T) []int {
	t.Helper()

	const targetCount = 400

	portsList := make([]int, 0, targetCount)
	seen := make(map[int]struct{})

	var lc net.ListenConfig

	for len(portsList) < targetCount {
		ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
		require.NoError(t, err)

		_, portStr, splitErr := net.SplitHostPort(ln.Addr().String())
		require.NoError(t, splitErr)

		_ = ln.Close()

		p, atoiErr := strconv.Atoi(portStr)
		require.NoError(t, atoiErr)

		if p < 1024 {
			continue
		}

		if _, ok := seen[p]; ok {
			continue
		}

		seen[p] = struct{}{}
		portsList = append(portsList, p)
	}

	return portsList
}

func cleanRedisItResources(t *testing.T, cli client.APIClient, serviceNames []string) {
	t.Helper()

	ctx := context.Background()
	servicesSet := make(map[string]bool, len(serviceNames))

	for _, name := range serviceNames {
		servicesSet[name] = true
	}

	all, err := cli.ContainerList(ctx, container.ListOptions{All: true})
	if err == nil {
		for _, c := range all {
			serviceLabel := c.Labels[labels.VervServiceLabel]
			isTracked := servicesSet[serviceLabel]
			isCandidate := false

			for _, name := range c.Names {
				if strings.Contains(name, "redis-it-cand-") {
					isCandidate = true
				}
			}

			if isTracked || isCandidate {
				_ = cli.ContainerRemove(ctx, c.ID, container.RemoveOptions{Force: true})
			}
		}
	}

	volList, err := cli.VolumeList(ctx, volume.ListOptions{})
	if err == nil {
		for _, vol := range volList.Volumes {
			if strings.Contains(vol.Name, "redis-it-cand-") {
				_ = cli.VolumeRemove(ctx, vol.Name, true)
			}

			for _, serviceName := range serviceNames {
				if vol.Name == serviceName+domain.RedisVolumeSuffix {
					_ = cli.VolumeRemove(ctx, vol.Name, true)
				}
			}
		}
	}
}

func awaitRedisTask(t *testing.T, ctx context.Context, engine jobs.Engine, entityID, action string, wantDone bool) {
	t.Helper()

	waitCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()

	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()

	for {
		res, err := engine.Latest(waitCtx, entityID, action)
		require.NoError(t, err)

		if res.Valid {
			status := res.V.Status
			if status == tasks_queries.VelezTaskStatusDONE {
				require.True(t, wantDone, "task unexpectedly DONE")

				return
			}

			if status == tasks_queries.VelezTaskStatusFAILED {
				if wantDone {
					require.FailNow(t, "redis task failed", res.V.Error.String)
				}

				return
			}
		}

		select {
		case <-waitCtx.Done():
			require.FailNow(t, "timed out waiting for redis task", entityID+"/"+action)
		case <-ticker.C:
		}
	}
}

func (h *redisItHarness) runtime(t *testing.T) container_runtime.ContainerRuntime {
	t.Helper()

	rt, err := h.runtimes.Runtime(t.Context(), environments.DefaultEnvironmentName)
	require.NoError(t, err)

	return rt
}

func (h *redisItHarness) rootSummary(t *testing.T, serviceName string) container.Summary {
	t.Helper()

	rt := h.runtime(t)
	listReq := &velez_api.ListSmerds_Request{Label: map[string]string{labels.VervServiceLabel: serviceName}}
	list, err := rt.ListContainers(t.Context(), listReq)
	require.NoError(t, err)

	for _, s := range list {
		if s.Labels[labels.VervServiceLabel] == serviceName &&
			s.Labels[labels.RedisInstanceLabel] != "" &&
			s.Labels[labels.RedisSentinelLabel] == "" {
			return s
		}
	}

	require.FailNow(t, "redis root not found", serviceName)

	return container.Summary{}
}

func (h *redisItHarness) groupSentinels(t *testing.T, group string) []container.Summary {
	t.Helper()

	rt := h.runtime(t)
	listReq := &velez_api.ListSmerds_Request{Label: map[string]string{labels.RedisSentinelLabel: group}}
	list, err := rt.ListContainers(t.Context(), listReq)
	require.NoError(t, err)

	out := make([]container.Summary, 0, len(list))
	for _, s := range list {
		if s.Labels[labels.RedisSentinelLabel] == group && s.Labels[labels.RedisInstanceLabel] == "" {
			out = append(out, s)
		}
	}

	return out
}

func boolPtrRedis(b bool) *bool { return &b }
