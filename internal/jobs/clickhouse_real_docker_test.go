//go:build docker_it

package jobs

import (
	"context"
	"maps"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/docker/go-connections/nat"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/docker/client"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/clickhouse"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/clients/node_clients/docker/dockerutils/parser"
	"go.vervstack.ru/Velez/internal/clients/node_clients/ports"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/service/service_manager/configresolver"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
	"go.vervstack.ru/Velez/internal/storage/environments"
	"go.vervstack.ru/Velez/internal/storage/local_storage"
	secretsstorage "go.vervstack.ru/Velez/internal/storage/secrets"
	"go.vervstack.ru/Velez/tests/test_helper"
)

const (
	chItImage       = "clickhouse/clickhouse-server:25.3"
	chItEnvName     = "PROD"
	chItHTTPTimeout = 8 * time.Minute
	chItBoxSmall    = "small"
)

type chItBoxLookup struct{}

func (chItBoxLookup) GetBox(_ context.Context, name string) (verv.Box, error) {
	return verv.Box{Name: name, Cpu: 1, RamMb: 1024}, nil
}

func (chItBoxLookup) ListBoxes(_ context.Context) ([]verv.Box, error) {
	return []verv.Box{{Name: chItBoxSmall, Cpu: 1, RamMb: 1024}}, nil
}

type chItResourceStorage struct {
	storage.ServiceResourcesStorage

	calls []string
}

func (r *chItResourceStorage) UpsertResource(_ context.Context, owner, resource, resourceType string) error {
	r.calls = append(r.calls, owner+"|"+resource+"|"+resourceType)

	return nil
}

type chItStorage struct {
	storage.Storage

	envs      storage.EnvironmentsStorage
	resources *chItResourceStorage
}

func (s *chItStorage) Environments() storage.EnvironmentsStorage {
	return s.envs
}

func (s *chItStorage) ServiceResources() storage.ServiceResourcesStorage {
	return s.resources
}

// chItVervServices drives CreateNewDeploy / Remove against the real Docker daemon through
// the real ContainerRuntime, copying Plain files before first start like create_smerd does.
type chItVervServices struct {
	service.VervServicesService

	cli client.APIClient

	mu           sync.Mutex
	rt           container_runtime.ContainerRuntime
	networkName  string
	services     map[string]domain.ServiceBaseInfo
	volumes      []string
	containerIDs []string
	plainPaths   map[string][]string
}

func (v *chItVervServices) CreateNewDeploy(ctx context.Context, req domain.CreateDeployReq) error {
	v.mu.Lock()
	defer v.mu.Unlock()

	smerdReq := req.CreateSmerd_Request
	serviceName := req.ServiceName

	labelMap := make(map[string]string, len(smerdReq.GetLabels()))
	maps.Copy(labelMap, smerdReq.GetLabels())

	image := smerdReq.GetImageName()
	if image == "" {
		image = chItImage
	}

	volumeName := domain.ClickhouseDataVolumeNameFor(serviceName)

	v.volumes = append(v.volumes, volumeName)

	cfg := &container.Config{
		Image:  image,
		Env:    parser.FromDockerEnv(smerdReq.GetEnv()),
		Labels: labelMap,
	}
	hostCfg := &container.HostConfig{
		NetworkMode:  container.NetworkMode(v.networkName),
		Mounts:       []mount.Mount{{Type: mount.TypeVolume, Source: volumeName, Target: domain.ClickhouseDataDir}},
		PortBindings: parser.FromPorts(smerdReq.GetSettings()),
	}
	netCfg := &network.NetworkingConfig{
		EndpointsConfig: map[string]*network.EndpointSettings{
			v.networkName: {Aliases: []string{serviceName}},
		},
	}

	createReq := container_runtime.ContainerCreateRequest{
		Config:           &container_runtime.ContainerConfig{Config: cfg},
		HostConfig:       &container_runtime.HostConfig{HostConfig: hostCfg},
		NetworkingConfig: &container_runtime.NetworkingConfig{NetworkingConfig: netCfg},
		ContainerName:    serviceName,
	}

	created, err := v.rt.ContainerCreate(ctx, createReq)
	if err != nil {
		return rerrors.Wrap(err, "test deploy adapter container create")
	}

	v.containerIDs = append(v.containerIDs, created.ID)

	plainSeen := make([]string, 0, len(smerdReq.GetPlain()))
	for _, file := range smerdReq.GetPlain() {
		plainSeen = append(plainSeen, file.GetPath())

		copyErr := v.rt.CopyToContainer(ctx, created.ID, file.GetPath(), file.GetContent(), clickhouseConfigFileMode)
		if copyErr != nil {
			return rerrors.Wrap(copyErr, "test deploy adapter copy plain file")
		}
	}

	startErr := v.rt.Start(ctx, created.ID)
	if startErr != nil {
		return rerrors.Wrap(startErr, "test deploy adapter start container")
	}

	if v.plainPaths == nil {
		v.plainPaths = make(map[string][]string)
	}

	v.plainPaths[serviceName] = plainSeen
	v.services[serviceName] = domain.ServiceBaseInfo{
		Name:        serviceName,
		DisplayName: req.DisplayName,
		Env:         chItEnvName,
		Status:      "running",
	}

	return nil
}

func (v *chItVervServices) Get(_ context.Context, req domain.GetServiceReq) (domain.Service, error) {
	v.mu.Lock()
	defer v.mu.Unlock()

	base, ok := v.services[req.Name]
	if !ok {
		return domain.Service{}, rerrors.Wrap(user_errors.ErrClickhouseInstanceNotFound)
	}

	return domain.Service{ServiceBaseInfo: base}, nil
}

func (v *chItVervServices) List(_ context.Context, _ domain.ListServicesReq) (domain.ServiceList, error) {
	v.mu.Lock()
	defer v.mu.Unlock()

	out := make([]domain.ServiceBaseInfo, 0, len(v.services))
	for _, base := range v.services {
		out = append(out, base)
	}

	return domain.ServiceList{Services: out}, nil
}

func (v *chItVervServices) Remove(ctx context.Context, req domain.RemoveServiceReq) error {
	v.mu.Lock()
	defer v.mu.Unlock()

	labelFilter := map[string]string{labels.VervServiceLabel: req.Name}
	listReq := &velez_api.ListSmerds_Request{Label: labelFilter}

	summaries, err := v.rt.ListContainers(ctx, listReq)
	if err != nil {
		return rerrors.Wrap(err)
	}

	for _, summary := range summaries {
		if summary.Labels[labels.VervServiceLabel] != req.Name {
			continue
		}

		removeOpts := container.RemoveOptions{Force: true}

		removeErr := v.cli.ContainerRemove(ctx, summary.ID, removeOpts)
		if removeErr != nil {
			return rerrors.Wrap(removeErr, "test adapter remove container")
		}
	}

	delete(v.services, req.Name)

	return nil
}

func chItFreeHostPort(t *testing.T) uint32 {
	t.Helper()

	lc := net.ListenConfig{}
	listener, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	defer func() { _ = listener.Close() }()

	addr, ok := listener.Addr().(*net.TCPAddr)
	require.True(t, ok)

	return uint32(addr.Port)
}

type chItDeps struct {
	runtimes       container_runtime.RuntimeResolver
	rt             container_runtime.ContainerRuntime
	adapter        *chItVervServices
	store          secrets.Store
	jobsEngine     Engine
	configResolver *configresolver.ServiceConfigResolverImpl
	boxes          chItBoxLookup
}

func (d *chItDeps) runCreateRoot(
	t *testing.T, ctx context.Context, rootBare string, rootHTTPPort uint32,
) *clickhouse.Client {
	t.Helper()

	adminUser := domain.ClickhouseAdminUserDefault
	published := true
	createReq := &velez_api.CreateClickhouseInstance_Request{
		Name:            rootBare,
		AdminUsername:   &adminUser,
		IsPortPublished: &published,
		Port:            &rootHTTPPort,
	}
	createPayload := &velez_api.CreateClickhouseInstanceTaskPayload{Request: createReq}

	err := (&ensureClickhouseSecretJob{store: d.store, payload: createPayload}).Do(ctx)
	require.NoError(t, err)

	portHolds := deployPortHolds{manager: ports.NewPortManager([]int{int(rootHTTPPort)}, nil)}

	err = (&resolveClickhousePortsJob{ports: portHolds, payload: createPayload}).Do(ctx)
	require.NoError(t, err)
	require.Equal(t, rootHTTPPort, createPayload.GetExposedPort())

	deployCreateJob := &deployClickhouseInstanceJob{
		boxes:          d.boxes,
		configResolver: d.configResolver,
		vervServices:   d.adapter,
		secretsStore:   d.store,
		jobsEngine:     d.jobsEngine,
		payload:        createPayload,
	}

	err = deployCreateJob.Do(ctx)
	require.NoError(t, err)

	rootFull := labels.ClickhouseNamePrefix + rootBare
	require.Contains(t, d.adapter.plainPaths[rootFull], domain.ClickhouseConfigPath)

	rootPassword, err := d.store.Get(ctx, domain.ClickhouseAdminPasswordSecretRef(rootBare))
	require.NoError(t, err)

	err = waitLocalClickhouseServiceReady(
		ctx, d.rt, chItEnvName, rootFull, adminUser, rootPassword, clickhouseHealthTimeout,
	)
	require.NoError(t, err)

	rootSummary, err := findLocalClickhouseContainer(ctx, d.rt, chItEnvName, rootFull)
	require.NoError(t, err)

	rootClient := clickhouse.NewExecClient(d.rt, rootSummary.ID, adminUser, rootPassword)

	return rootClient
}

func (d *chItDeps) runAddNodeSteps(t *testing.T, ctx context.Context, targetBare, newBare, role string) {
	t.Helper()

	targetName := targetBare
	req := &velez_api.AddClickhouseNode_Request{Name: newBare, TargetName: &targetName}

	if role != "" {
		req.Role = &role
	}

	payload := &velez_api.AddClickhouseNodeTaskPayload{Request: req}
	jobCtx := ctx

	resolveJob := &resolveAddClickhouseGroupJob{runtimes: d.runtimes, vervServices: d.adapter, payload: payload}
	require.NoError(t, resolveJob.Do(jobCtx))

	secretJob := &ensureAddClickhouseSecretJob{secretsStore: d.store, runtimes: d.runtimes, payload: payload}
	require.NoError(t, secretJob.Do(jobCtx))

	portsJob := &resolveAddClickhousePortsJob{ports: deployPortHolds{}, payload: payload}
	require.NoError(t, portsJob.Do(jobCtx))

	updateJob := &updateGroupClickhouseConfigJob{secretsStore: d.store, runtimes: d.runtimes, payload: payload}
	require.NoError(t, updateJob.Do(jobCtx))

	deployJob := &deployAddClickhouseNodeJob{
		boxes: d.boxes, secretsStore: d.store, vervServices: d.adapter, configResolver: d.configResolver,
		jobsEngine: d.jobsEngine, runtimes: d.runtimes, payload: payload,
	}
	require.NoError(t, deployJob.Do(jobCtx))

	joinJob := &joinClickhouseKeeperJob{runtimes: d.runtimes, secretsStore: d.store, payload: payload}
	require.NoError(t, joinJob.Do(jobCtx))

	waitJob := &waitAddClickhouseReadyJob{runtimes: d.runtimes, secrets: d.store, payload: payload}
	require.NoError(t, waitJob.Do(jobCtx))

	if role == domain.ClickhouseRoleShard {
		verifyJob := &verifyClickhouseShardJob{secretsStore: d.store, runtimes: d.runtimes, payload: payload}
		require.NoError(t, verifyJob.Do(jobCtx))

		return
	}

	syncJob := &syncAddClickhouseDataJob{secretsStore: d.store, runtimes: d.runtimes, payload: payload}
	require.NoError(t, syncJob.Do(jobCtx))
}

func chItCountRows(ctx context.Context, t *testing.T, client *clickhouse.Client, table string) uint64 {
	t.Helper()

	rows, err := client.Query(ctx, "SELECT count() AS n FROM "+table)
	require.NoError(t, err)
	require.NotEmpty(t, rows)

	return clickhouse.Uint64Value(rows[0], "n")
}

func Test_ClickhouseAAS_RealDockerJobLifecycle(t *testing.T) {
	cli := test_helper.NewRealDockerAPI(t)
	ctx, cancel := context.WithTimeout(context.Background(), chItHTTPTimeout)

	defer cancel()

	_, err := cli.Ping(ctx)
	require.NoError(t, err)

	suffix := strings.ToLower(uuid.NewString()[:8])
	rootBare := "chm" + suffix
	replicaBare := "chr" + suffix
	shardBare := "chs" + suffix
	rootFull := labels.ClickhouseNamePrefix + rootBare
	replicaFull := labels.ClickhouseNamePrefix + replicaBare
	shardFull := labels.ClickhouseNamePrefix + shardBare

	netName := "chit-" + suffix
	netResp, err := cli.NetworkCreate(ctx, netName, network.CreateOptions{})
	require.NoError(t, err)

	runtimes := container_runtime.NewResolver(cli, "", nil, nil, container_runtime.WithDefaultSuffix(""))
	rt, err := runtimes.Runtime(ctx, chItEnvName)
	require.NoError(t, err)

	adapter := &chItVervServices{
		rt: rt, cli: cli, networkName: netName, services: make(map[string]domain.ServiceBaseInfo),
	}

	t.Cleanup(func() {
		cleanCtx, cancelClean := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancelClean()

		removeOpts := container.RemoveOptions{Force: true}
		for _, id := range adapter.containerIDs {
			_ = cli.ContainerRemove(cleanCtx, id, removeOpts)
		}

		for _, vol := range adapter.volumes {
			_ = cli.VolumeRemove(cleanCtx, vol, true)
		}

		_ = cli.NetworkRemove(cleanCtx, netResp.ID)
	})

	dataStorage := &chItStorage{
		envs:      environments.NewStatic([]string{chItEnvName}, ""),
		resources: &chItResourceStorage{},
	}

	jobsEngine := NewEngine(local_storage.NewTasksStorage(), local_storage.NewJobsStorage())
	deps := &chItDeps{
		runtimes: runtimes, rt: rt, adapter: adapter,
		store:          secrets.NewForStorage(secretsstorage.NewStatic()),
		jobsEngine:     jobsEngine,
		configResolver: configresolver.New(nil, nil, runtimes),
		boxes:          chItBoxLookup{},
	}

	rootClient := deps.runCreateRoot(t, ctx, rootBare, chItFreeHostPort(t))
	rootPassword, err := deps.store.Get(ctx, domain.ClickhouseAdminPasswordSecretRef(rootBare))
	require.NoError(t, err)

	rootSummary, err := findLocalClickhouseContainer(ctx, rt, chItEnvName, rootFull)
	require.NoError(t, err)

	rootInfoBefore, _, err := rt.Inspect(ctx, rootSummary.ID)
	require.NoError(t, err)

	nativePortKey := nat.Port("9000/tcp")
	httpPortKey := nat.Port("8123/tcp")

	require.Empty(t, rootInfoBefore.HostConfig.PortBindings[nativePortKey])
	require.NotEmpty(t, rootInfoBefore.HostConfig.PortBindings[httpPortKey])

	require.NoError(t, rootClient.CreateDatabase(ctx, "repdb", true))

	repTableDDL := "CREATE TABLE repdb.events (id UInt64, v String) ENGINE = ReplicatedMergeTree ORDER BY id"

	_, err = rootClient.Query(ctx, repTableDDL)
	require.NoError(t, err)

	_, err = rootClient.Query(ctx, "INSERT INTO repdb.events VALUES (1, 'a'), (2, 'b'), (3, 'c')")
	require.NoError(t, err)

	require.NoError(t, rootClient.CreateDatabase(ctx, "atomicdb", false))

	atomicTableDDL := "CREATE TABLE atomicdb.m (id UInt64) " +
		"ENGINE = ReplicatedMergeTree('/clickhouse/tables/{shard}/atomicdb/m', '{replica}') ORDER BY id"

	_, err = rootClient.Query(ctx, atomicTableDDL)
	require.NoError(t, err)

	_, err = rootClient.Query(ctx, "INSERT INTO atomicdb.m VALUES (10), (20)")
	require.NoError(t, err)

	deps.runAddNodeSteps(t, ctx, rootBare, replicaBare, domain.ClickhouseRoleReplica)

	replicaSummary, err := findLocalClickhouseContainer(ctx, rt, chItEnvName, replicaFull)
	require.NoError(t, err)

	replicaClient := clickhouse.NewExecClient(rt, replicaSummary.ID, domain.ClickhouseAdminUserDefault, rootPassword)

	require.Eventually(t, func() bool {
		return chItCountRows(ctx, t, replicaClient, "repdb.events") == 3 &&
			chItCountRows(ctx, t, replicaClient, "atomicdb.m") == 2
	}, 60*time.Second, time.Second, "expected source rows to appear on new replica")

	_, err = replicaClient.Query(ctx, "INSERT INTO repdb.events VALUES (4, 'from-replica')")
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		return chItCountRows(ctx, t, rootClient, "repdb.events") == 4
	}, 30*time.Second, time.Second)

	_, err = rootClient.Query(ctx, "INSERT INTO repdb.events VALUES (5, 'from-master')")
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		return chItCountRows(ctx, t, replicaClient, "repdb.events") == 5
	}, 30*time.Second, time.Second)

	rootInfoAfterJoin, _, err := rt.Inspect(ctx, rootSummary.ID)
	require.NoError(t, err)
	require.Equal(t, rootInfoBefore.State.StartedAt, rootInfoAfterJoin.State.StartedAt)

	deps.runAddNodeSteps(t, ctx, rootBare, shardBare, domain.ClickhouseRoleShard)

	clusterQuery := "SELECT count(DISTINCT shard_num) AS shards FROM system.clusters WHERE cluster = 'default'"
	clusterRows, err := rootClient.Query(ctx, clusterQuery)
	require.NoError(t, err)
	require.NotEmpty(t, clusterRows)
	require.GreaterOrEqual(t, clickhouse.Uint64Value(clusterRows[0], "shards"), uint64(2))

	err = (&removeClickhouseServiceJob{services: adapter, name: replicaFull}).Do(ctx)
	require.NoError(t, err)

	dropHandler := &dropClickhouseInstanceHandler{runtimes: runtimes, secrets: deps.store, storage: dataStorage}
	volCleanup := &cleanupClickhouseVolumesJob{handler: dropHandler, name: replicaFull, environment: chItEnvName}
	require.NoError(t, volCleanup.Do(ctx))
	require.NoError(t, (&deleteClickhouseSecretsJob{store: deps.store, name: replicaFull}).Do(ctx))

	require.Equal(t, uint64(5), chItCountRows(ctx, t, rootClient, "repdb.events"))

	_, replicaSecretErr := deps.store.Get(ctx, domain.ClickhouseAdminPasswordSecretRef(replicaBare))
	require.ErrorIs(t, replicaSecretErr, user_errors.ErrSecretNotFound)

	for _, serviceName := range []string{rootFull, shardFull} {
		require.NoError(t, (&removeClickhouseServiceJob{services: adapter, name: serviceName}).Do(ctx))

		svcVolCleanup := &cleanupClickhouseVolumesJob{handler: dropHandler, name: serviceName, environment: chItEnvName}
		require.NoError(t, svcVolCleanup.Do(ctx))
	}

	for _, serviceName := range []string{rootFull, replicaFull, shardFull} {
		lblFilter := map[string]string{labels.VervServiceLabel: serviceName}
		lreq := &velez_api.ListSmerds_Request{Label: lblFilter}
		list, listErr := rt.ListContainers(ctx, lreq)
		require.NoError(t, listErr)
		require.Empty(t, list)
	}
}

func Test_ClickhouseOnboarding_RealDockerCredentialVerifyAndConfig(t *testing.T) {
	cli := test_helper.NewRealDockerAPI(t)
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)

	defer cancel()

	suffix := strings.ToLower(uuid.NewString()[:8])
	candName := "ch-cand-" + suffix
	candPass := "cand-secret-pw"

	cfg := &container.Config{
		Image: chItImage,
		Env:   []string{"CLICKHOUSE_USER=default", "CLICKHOUSE_PASSWORD=" + candPass},
	}
	volumeName := candName + "-data"
	hostCfg := &container.HostConfig{
		Mounts: []mount.Mount{{Type: mount.TypeVolume, Source: volumeName, Target: domain.ClickhouseDataDir}},
	}
	netCfg := &network.NetworkingConfig{}

	created, err := cli.ContainerCreate(ctx, cfg, hostCfg, netCfg, nil, candName)
	require.NoError(t, err)

	t.Cleanup(func() {
		cleanCtx, cancelClean := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancelClean()

		_ = cli.ContainerRemove(cleanCtx, created.ID, container.RemoveOptions{Force: true})
		_ = cli.VolumeRemove(cleanCtx, volumeName, true)
	})

	err = cli.ContainerStart(ctx, created.ID, container.StartOptions{})
	require.NoError(t, err)

	runtimes := container_runtime.NewResolver(cli, "", nil, nil, container_runtime.WithDefaultSuffix(""))
	rt, err := runtimes.Runtime(ctx, "")
	require.NoError(t, err)

	store := secrets.NewForStorage(secretsstorage.NewStatic())

	goodClient := clickhouse.NewInspectedExecClient(rt, created.ID, domain.ClickhouseAdminUserDefault, candPass)

	require.Eventually(t, func() bool {
		return goodClient.Ping(ctx) == nil
	}, 90*time.Second, 2*time.Second)

	emptyEnv := map[string]string{}

	_, err = verifyClickhouseOnboardCredentials(
		ctx, rt, created.ID, emptyEnv, domain.ClickhouseAdminUserDefault, "wrong-password",
	)
	require.ErrorIs(t, err, user_errors.ErrClickhouseCredentialsInvalid)

	login, err := verifyClickhouseOnboardCredentials(ctx, rt, created.ID, map[string]string{
		"CLICKHOUSE_USER": domain.ClickhouseAdminUserDefault, "CLICKHOUSE_PASSWORD": candPass,
	}, domain.ClickhouseAdminUserDefault, "")
	require.NoError(t, err)
	require.Equal(t, candPass, login.Password)

	serviceName := labels.ClickhouseNamePrefix + "chonb" + suffix
	bare := strings.TrimPrefix(serviceName, labels.ClickhouseNamePrefix)
	require.NoError(t, store.Put(ctx, domain.ClickhouseAdminPasswordSecretRef(bare), login.Password))

	// Seed pre-existing data on candidate volume before applying velez.xml + restart.
	_, err = goodClient.Query(ctx, "CREATE DATABASE keepdb ENGINE = Atomic")
	require.NoError(t, err)

	_, err = goodClient.Query(ctx, "CREATE TABLE keepdb.rows (id UInt64) ENGINE = MergeTree ORDER BY id")
	require.NoError(t, err)

	_, err = goodClient.Query(ctx, "INSERT INTO keepdb.rows VALUES (42)")
	require.NoError(t, err)

	configureJob := &configureClickhouseOnboardJob{
		runtimes: runtimes,
		secrets:  store,
		payload: &velez_api.RegisterContainerTaskPayload{
			ServiceName:             serviceName,
			ContainerId:             created.ID,
			Environment:             "",
			ClickhouseAdminUsername: domain.ClickhouseAdminUserDefault,
			Pattern:                 velez_api.ServicePattern_SERVICE_PATTERN_CLICKHOUSE,
		},
	}

	err = configureJob.Do(ctx)
	require.NoError(t, err)

	// Data written before config restart survives, and embedded Keeper now runs.
	afterClient := clickhouse.NewInspectedExecClient(rt, created.ID, domain.ClickhouseAdminUserDefault, candPass)
	rows, err := afterClient.Query(ctx, "SELECT id FROM keepdb.rows")
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, uint64(42), clickhouse.Uint64Value(rows[0], "id"))

	keeperQuery := "SELECT count() AS n FROM system.zookeeper_connection WHERE index IS NOT NULL"
	keeperRows, err := afterClient.Query(ctx, keeperQuery)
	require.NoError(t, err)
	require.Equal(t, uint64(1), clickhouse.Uint64Value(keeperRows[0], "n"))
}
