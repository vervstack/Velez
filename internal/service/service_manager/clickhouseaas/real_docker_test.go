//go:build docker_it
// +build docker_it

package clickhouseaas_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"github.com/docker/docker/api/types/network"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/clickhouse"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/service/service_manager/clickhouseaas"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
	"go.vervstack.ru/Velez/internal/storage/environments"
	"go.vervstack.ru/Velez/internal/storage/local_storage"
	secretsstorage "go.vervstack.ru/Velez/internal/storage/secrets"
	"go.vervstack.ru/Velez/tests/test_helper"
)

type chSvcEnvStorage struct {
	storage.Storage

	envs storage.EnvironmentsStorage
}

func (s chSvcEnvStorage) Environments() storage.EnvironmentsStorage {
	return s.envs
}

// chSvcVervServices builds VervServicesService metadata by reading real Docker labels on managed containers.
type chSvcVervServices struct {
	service.VervServicesService

	rt container_runtime.ContainerRuntime
}

func (v chSvcVervServices) List(ctx context.Context, _ domain.ListServicesReq) (domain.ServiceList, error) {
	listReq := &velez_api.ListSmerds_Request{}

	summaries, err := v.rt.ListContainers(ctx, listReq)
	if err != nil {
		return domain.ServiceList{}, rerrors.Wrap(err)
	}

	out := make([]domain.ServiceBaseInfo, 0)
	seen := map[string]bool{}

	for _, summary := range summaries {
		name := summary.Labels[labels.VervServiceLabel]
		if name == "" || summary.Labels[labels.ClickhouseInstanceLabel] == "" || seen[name] {
			continue
		}

		seen[name] = true
		out = append(out, domain.ServiceBaseInfo{
			Name:        name,
			DisplayName: summary.Labels[labels.DisplayNameLabel],
			Env:         environments.DefaultEnvironmentName,
			Status:      summary.State,
		})
	}

	return domain.ServiceList{Services: out}, nil
}

func (v chSvcVervServices) Get(ctx context.Context, req domain.GetServiceReq) (domain.Service, error) {
	list, err := v.List(ctx, domain.ListServicesReq{})
	if err != nil {
		return domain.Service{}, rerrors.Wrap(err)
	}

	for _, svc := range list.Services {
		if svc.Name == req.Name {
			return domain.Service{ServiceBaseInfo: svc}, nil
		}
	}

	return domain.Service{}, rerrors.Wrap(user_errors.ErrClickhouseInstanceNotFound)
}

const (
	chSvcPassword = "group-admin-pw-123"
)

type chSvcFixture struct {
	svc1Full  string
	svc2Full  string
	svc3Full  string
	groupBare string
	password  string
	clients   map[string]*clickhouse.Client
}

func chSvcStartFixture(
	t *testing.T,
) (
	*chSvcFixture, context.Context, container_runtime.RuntimeResolver, container_runtime.ContainerRuntime, secrets.Store,
) {
	t.Helper()

	cli := test_helper.NewRealDockerAPI(t)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	t.Cleanup(cancel)

	suffix := strings.ToLower(uuid.NewString()[:8])
	groupBare := "chsg" + suffix
	svc1Full := labels.ClickhouseNamePrefix + groupBare
	svc2Full := labels.ClickhouseNamePrefix + "chs1" + suffix
	svc3Full := labels.ClickhouseNamePrefix + "chsh" + suffix

	netName := "chsvc-" + suffix
	netResp, err := cli.NetworkCreate(ctx, netName, network.CreateOptions{})
	require.NoError(t, err)

	runtimes := container_runtime.NewResolver(cli, "", nil, nil, container_runtime.WithDefaultSuffix(""))
	rt, err := runtimes.Runtime(ctx, environments.DefaultEnvironmentName)
	require.NoError(t, err)

	ids := make([]string, 0, 3)
	vols := make([]string, 0, 3)

	t.Cleanup(func() {
		cleanCtx, cancelClean := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancelClean()

		for _, id := range ids {
			_ = cli.ContainerRemove(cleanCtx, id, container.RemoveOptions{Force: true})
		}

		for _, vol := range vols {
			_ = cli.VolumeRemove(cleanCtx, vol, true)
		}

		_ = cli.NetworkRemove(cleanCtx, netResp.ID)
	})

	store := secrets.NewForStorage(secretsstorage.NewStatic())

	bares := []string{
		groupBare, strings.TrimPrefix(svc2Full, labels.ClickhouseNamePrefix),
		strings.TrimPrefix(svc3Full, labels.ClickhouseNamePrefix),
	}
	for _, bare := range bares {
		require.NoError(t, store.Put(ctx, domain.ClickhouseAdminPasswordSecretRef(bare), chSvcPassword))
	}

	type memberSpec struct {
		full     string
		keeperID uint32
		shard    uint32
	}

	specs := []memberSpec{
		{full: svc1Full, keeperID: 1, shard: 1},
		{full: svc2Full, keeperID: 2, shard: 1},
		{full: svc3Full, keeperID: 3, shard: 2},
	}

	members := make([]clickhouse.Member, 0, len(specs))
	for _, sp := range specs {
		members = append(members, clickhouse.Member{
			KeeperId: sp.keeperID, Shard: sp.shard, Replica: sp.full, Host: sp.full,
			NativePort: 9000, InterserverPort: 9009, KeeperHost: sp.full, KeeperPort: 9181,
			RaftHost: sp.full, RaftPort: 9234,
		})
	}

	for idx, sp := range specs {
		created := startChSvcNode(t, ctx, rt, netName, sp.full, groupBare, members, idx)

		ids = append(ids, created.ID)
		vols = append(vols, domain.ClickhouseDataVolumeNameFor(sp.full))
	}

	clients := make(map[string]*clickhouse.Client, len(specs))
	for i, sp := range specs {
		require.Eventually(t, func() bool {
			c := clickhouse.NewExecClient(rt, ids[i], domain.ClickhouseAdminUserDefault, chSvcPassword)

			return c.Ping(ctx) == nil
		}, 120*time.Second, 2*time.Second)

		clients[sp.full] = clickhouse.NewExecClient(rt, ids[i], domain.ClickhouseAdminUserDefault, chSvcPassword)
	}

	fixture := &chSvcFixture{
		svc1Full: svc1Full, svc2Full: svc2Full, svc3Full: svc3Full,
		groupBare: groupBare, password: chSvcPassword, clients: clients,
	}

	return fixture, ctx, runtimes, rt, store
}

func startChSvcNode(
	t *testing.T, ctx context.Context, rt container_runtime.ContainerRuntime, netName, serviceName, group string,
	members []clickhouse.Member, idx int,
) container.CreateResponse {
	t.Helper()

	vol := domain.ClickhouseDataVolumeNameFor(serviceName)
	lbls := domain.ClickhouseLabels(serviceName, group, members[idx].Shard, members[idx].KeeperId, serviceName, "")
	envList := []string{
		"CLICKHOUSE_USER=" + domain.ClickhouseAdminUserDefault,
		"CLICKHOUSE_PASSWORD=" + chSvcPassword,
		"CLICKHOUSE_DEFAULT_ACCESS_MANAGEMENT=1",
	}
	cfg := &container.Config{Image: "clickhouse/clickhouse-server:25.3", Env: envList, Labels: lbls}
	hostCfg := &container.HostConfig{
		NetworkMode: container.NetworkMode(netName),
		Mounts:      []mount.Mount{{Type: mount.TypeVolume, Source: vol, Target: domain.ClickhouseDataDir}},
	}
	netCfg := &network.NetworkingConfig{
		EndpointsConfig: map[string]*network.EndpointSettings{netName: {Aliases: []string{serviceName}}},
	}
	createReq := container_runtime.ContainerCreateRequest{
		Config:           &container_runtime.ContainerConfig{Config: cfg},
		HostConfig:       &container_runtime.HostConfig{HostConfig: hostCfg},
		NetworkingConfig: &container_runtime.NetworkingConfig{NetworkingConfig: netCfg},
		ContainerName:    serviceName,
	}

	created, err := rt.ContainerCreate(ctx, createReq)
	require.NoError(t, err)

	var renderMembers []clickhouse.Member

	if members[idx].Shard == 1 {
		renderMembers = []clickhouse.Member{members[0], members[1]}
	} else {
		renderMembers = []clickhouse.Member{members[2]}
	}

	selfMember := members[idx]
	xmlData, err := clickhouse.RenderConfig(
		selfMember, renderMembers, domain.ClickhouseAdminUserDefault, chSvcPassword,
	)
	require.NoError(t, err)
	require.NoError(t, rt.CopyToContainer(ctx, created.ID, domain.ClickhouseConfigPath, xmlData, 0o644))
	require.NoError(t, rt.Start(ctx, created.ID))

	return created
}

func Test_ClickhouseService_RealDockerDatabasesTopologyAndCredentials(t *testing.T) {
	f, ctx, runtimes, rt, store := chSvcStartFixture(t)
	svc := clickhouseaas.New(
		chSvcEnvStorage{envs: environments.NewStatic([]string{environments.DefaultEnvironmentName}, "")},
		chSvcVervServices{rt: rt},
		store,
		jobs.NewEngine(local_storage.NewTasksStorage(), local_storage.NewJobsStorage()),
		runtimes,
		nil,
	)

	t.Run("create and list replicated database across same-shard replicas only", func(t *testing.T) {
		_, err := svc.CreateDatabase(ctx, &velez_api.CreateClickhouseDatabase_Request{
			InstanceName: f.groupBare, Name: "analytics",
		})
		require.NoError(t, err)

		for _, full := range []string{f.svc1Full, f.svc2Full} {
			rows, qErr := f.clients[full].Query(ctx, "SELECT engine FROM system.databases WHERE name = 'analytics'")
			require.NoError(t, qErr)
			require.Len(t, rows, 1, "replicated database must exist on both shard-1 members")
			require.Equal(t, "Replicated", clickhouse.StringValue(rows[0], "engine"))
		}

		// Shard 2 must NOT receive shard 1 database.
		rows, qErr := f.clients[f.svc3Full].Query(ctx, "SELECT engine FROM system.databases WHERE name = 'analytics'")
		require.NoError(t, qErr)
		require.Empty(t, rows)

		list, listErr := svc.ListDatabases(ctx, f.groupBare)
		require.NoError(t, listErr)

		names := make([]string, 0, len(list.GetDatabases()))
		for _, db := range list.GetDatabases() {
			names = append(names, db.GetName())
			require.NotEqual(t, "system", db.GetName())
		}

		require.Contains(t, names, "analytics")
		require.NotContains(t, names, "default")
		require.NotContains(t, names, "information_schema")

		_, err = svc.CreateDatabase(ctx, &velez_api.CreateClickhouseDatabase_Request{
			InstanceName: f.groupBare, Name: "system",
		})
		require.ErrorIs(t, err, user_errors.ErrClickhouseDatabaseSystem)

		_, err = svc.CreateDatabase(ctx, &velez_api.CreateClickhouseDatabase_Request{
			InstanceName: f.groupBare, Name: "bad-name",
		})
		require.ErrorIs(t, err, user_errors.ErrClickhouseDatabaseInvalid)
	})

	t.Run("plain database created only on target node and deleted on target", func(t *testing.T) {
		falseRep := false
		_, err := svc.CreateDatabase(ctx, &velez_api.CreateClickhouseDatabase_Request{
			InstanceName: f.groupBare, Name: "localdb", Replicated: &falseRep,
		})
		require.NoError(t, err)

		rowsTarget, err := f.clients[f.svc1Full].Query(ctx, "SELECT engine FROM system.databases WHERE name = 'localdb'")
		require.NoError(t, err)
		require.Len(t, rowsTarget, 1)

		rowsPeer, err := f.clients[f.svc2Full].Query(ctx, "SELECT engine FROM system.databases WHERE name = 'localdb'")
		require.NoError(t, err)
		require.Empty(t, rowsPeer)

		_, err = svc.DeleteDatabase(ctx, &velez_api.DeleteClickhouseDatabase_Request{
			InstanceName: f.groupBare, Name: "localdb",
		})
		require.NoError(t, err)

		rowsAfter, err := f.clients[f.svc1Full].Query(ctx, "SELECT engine FROM system.databases WHERE name = 'localdb'")
		require.NoError(t, err)
		require.Empty(t, rowsAfter)
	})

	t.Run("delete replicated database cleans same-shard members", func(t *testing.T) {
		_, err := svc.DeleteDatabase(ctx, &velez_api.DeleteClickhouseDatabase_Request{
			InstanceName: f.groupBare, Name: "analytics",
		})
		require.NoError(t, err)

		for _, full := range []string{f.svc1Full, f.svc2Full} {
			rows, qErr := f.clients[full].Query(ctx, "SELECT name FROM system.databases WHERE name = 'analytics'")
			require.NoError(t, qErr)
			require.Empty(t, rows)
		}
	})

	t.Run("credentials topology and instance list are label derived and never leak password in list", func(t *testing.T) {
		cred, err := svc.GetInstanceCredentials(ctx, f.groupBare)
		require.NoError(t, err)
		require.Equal(t, f.password, cred.GetAdminPassword())
		require.Equal(t, domain.ClickhouseAdminUserDefault, cred.GetAdminUsername())
		require.Contains(t, cred.GetInternalHttpUrl(), "8123")
		require.NotEmpty(t, cred.GetWebUiUrl())
		require.Contains(t, cred.GetWebUiUrl(), "/play")
		require.NotContains(t, cred.GetInternalHttpUrl(), f.password)
		require.NotContains(t, cred.GetWebUiUrl(), f.password)

		topo, err := svc.GetTopology(ctx, f.groupBare)
		require.NoError(t, err)
		require.Equal(t, f.groupBare, topo.GetGroup())
		require.Len(t, topo.GetShards(), 2)
		require.ElementsMatch(t, []uint32{1, 2, 3}, topo.GetKeeperServerIds())

		list, err := svc.ListInstances(ctx)
		require.NoError(t, err)
		require.Equal(t, uint32(3), list.GetTotal())

		for _, inst := range list.GetInstances() {
			require.NotContains(t, inst.GetDisplayName(), "clickhouse_")
			require.NotEmpty(t, inst.GetGroup())
		}
	})
}
