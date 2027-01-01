package verv_services

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/stretchr/testify/require"
	"go.redsock.ru/rerrors"
	"go.vervstack.ru/matreshka/pkg/matreshka"
	"go.vervstack.ru/matreshka/pkg/matreshka/environment"
	"go.vervstack.ru/matreshka/pkg/matreshka/resources"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/cluster/env"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/deployments_queries"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/tasks_queries"
)

const (
	testOwnerService = "zpotify"
	testBareHashLen  = 6
)

var bareNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,31}$`)

type stubVervonomiconSource struct {
	files map[string][]byte
	err   error
}

func (s *stubVervonomiconSource) Read(_ context.Context, _, _ string) (map[string][]byte, error) {
	return s.files, s.err
}

type stubInstanceLookup struct {
	calls  int
	exists func(call int, environment, serviceName, resourceType string) bool
	err    error
}

func (l *stubInstanceLookup) Exists(
	_ context.Context, environment, serviceName, resourceType string,
) (bool, error) {
	l.calls++

	if l.err != nil {
		return false, l.err
	}

	if l.exists != nil {
		return l.exists(l.calls, environment, serviceName, resourceType), nil
	}

	return false, nil
}

type stubTaskEngine struct {
	enqueueFunc func(
		ctx context.Context, entityID, action string, payload any,
	) (tasks_queries.VelezTask, error)
	watchFunc func(
		ctx context.Context, entityID, action string, afterTaskID int64,
	) <-chan tasks_queries.VelezTask
	latestFunc func(
		ctx context.Context, entityID, action string,
	) (sql.Null[tasks_queries.VelezTask], error)

	enqueueCalls int
	watchCalls   int
	afterTaskIDs []int64
	entities     []string
	actions      []string
	payloads     []any
}

func (s *stubTaskEngine) EnqueueReplacing(
	ctx context.Context, entityID, action string, initialContext any,
) (tasks_queries.VelezTask, error) {
	s.enqueueCalls++

	s.entities = append(s.entities, entityID)
	s.actions = append(s.actions, action)
	s.payloads = append(s.payloads, initialContext)

	if s.enqueueFunc != nil {
		return s.enqueueFunc(ctx, entityID, action, initialContext)
	}

	return tasks_queries.VelezTask{ID: 100, Status: tasks_queries.VelezTaskStatusPENDING}, nil
}

func (s *stubTaskEngine) WatchAfter(
	ctx context.Context, entityID, action string, afterTaskID int64,
) <-chan tasks_queries.VelezTask {
	s.watchCalls++

	s.afterTaskIDs = append(s.afterTaskIDs, afterTaskID)

	if s.watchFunc != nil {
		return s.watchFunc(ctx, entityID, action, afterTaskID)
	}

	ch := make(chan tasks_queries.VelezTask, 1)
	ch <- tasks_queries.VelezTask{ID: afterTaskID + 1, Status: tasks_queries.VelezTaskStatusDONE}

	close(ch)

	return ch
}

func (s *stubTaskEngine) Latest(
	ctx context.Context, entityID, action string,
) (sql.Null[tasks_queries.VelezTask], error) {
	if s.latestFunc != nil {
		return s.latestFunc(ctx, entityID, action)
	}

	return sql.Null[tasks_queries.VelezTask]{}, nil
}

type stubRedisCredentials struct {
	resp  *velez_api.GetRedisInstanceCredentials_Response
	err   error
	names []string
}

func (s *stubRedisCredentials) GetInstanceCredentials(
	_ context.Context, name string,
) (*velez_api.GetRedisInstanceCredentials_Response, error) {
	s.names = append(s.names, name)

	return s.resp, s.err
}

type stubClickhouseCredentials struct {
	resp  *velez_api.GetClickhouseInstanceCredentials_Response
	err   error
	names []string
}

func (s *stubClickhouseCredentials) GetInstanceCredentials(
	_ context.Context, name string,
) (*velez_api.GetClickhouseInstanceCredentials_Response, error) {
	s.names = append(s.names, name)

	return s.resp, s.err
}

type declarativeDeployHarness struct {
	service     *VervServicesServiceImpl
	tasks       *stubTaskEngine
	redisCreds  *stubRedisCredentials
	chCreds     *stubClickhouseCredentials
	lookup      *stubInstanceLookup
	deployments *testDeploymentsStorage
	services    *testServicesStorageWithGetByName
	serviceRes  *fakeServiceResourcesStorage

	upsertCalls    int
	upsertOwners   []string
	upsertNames    []string
	upsertTypes    []string
	deployedLaunch domain.LaunchSmerd
}

func newDeclarativeDeployHarness(
	t *testing.T, resourcesYAML, appExtraYAML string, appConfig matreshka.AppConfig,
) *declarativeDeployHarness {
	t.Helper()

	files := map[string][]byte{
		"vervonomicon.yaml": []byte("version: '1'\nservice:\n  name: zpotify\n"),
		"deployment.yaml":   []byte("app:\n  restart: unless_stopped\n" + appExtraYAML),
	}

	if resourcesYAML != "" {
		files["resources.yaml"] = []byte(resourcesYAML)
	}

	h := &declarativeDeployHarness{
		tasks:      &stubTaskEngine{},
		redisCreds: &stubRedisCredentials{},
		chCreds:    &stubClickhouseCredentials{},
		lookup:     &stubInstanceLookup{},
		services:   &testServicesStorageWithGetByName{},
		serviceRes: &fakeServiceResourcesStorage{},
	}

	h.deployments = &testDeploymentsStorage{
		createSpecificationFunc: func(
			_ context.Context, params deployments_queries.CreateSpecificationParams,
		) (int64, error) {
			err := json.Unmarshal(params.VervPayload.RawMessage, &h.deployedLaunch)
			if err != nil {
				return 0, rerrors.Wrap(err)
			}

			return 1, nil
		},
	}

	h.serviceRes.upsertFunc = func(_ context.Context, owner, name, resType string) error {
		h.upsertCalls++

		h.upsertOwners = append(h.upsertOwners, owner)
		h.upsertNames = append(h.upsertNames, name)
		h.upsertTypes = append(h.upsertTypes, resType)

		return nil
	}

	store := &testStorage{
		services:         h.services,
		deployments:      h.deployments,
		serviceResources: h.serviceRes,
		txManager:        fakeTransactor{},
	}

	configSvc := &fakeConfigurationService{
		getVervFromApiFunc: func(_ context.Context, _ domain.ConfigMeta) (matreshka.AppConfig, error) {
			return appConfig, nil
		},
	}

	svc := New(store, nil, nil, nil, &stubVervonomiconSource{files: files}, configSvc, nil)
	svc.SetDeclarativeResourceProvisioning(h.tasks, h.redisCreds, h.chCreds)

	svc.instanceLookup = h.lookup
	h.service = svc

	return h
}

func (h *declarativeDeployHarness) deploy(ctx context.Context) error {
	return h.service.CreateDeployFromVervonomicon(ctx, domain.CreateDeployFromVervonomiconReq{
		ServiceName: testOwnerService,
		Environment: "staging",
		Image:       "registry.example/zpotify:1",
	})
}

func (h *declarativeDeployHarness) requireDeployedRequest(t *testing.T) *velez_api.CreateSmerd_Request {
	t.Helper()
	require.Equal(t, 1, h.deployments.createSpecificationCalls)
	require.NotNil(t, h.deployedLaunch.CreateSmerd_Request)

	return h.deployedLaunch.CreateSmerd_Request
}

func taskStream(tasks ...tasks_queries.VelezTask) <-chan tasks_queries.VelezTask {
	ch := make(chan tasks_queries.VelezTask, len(tasks))
	for _, task := range tasks {
		ch <- task
	}

	close(ch)

	return ch
}

func TestDeterministicResourceBareName(t *testing.T) {
	cases := []struct {
		owner string
		res   string
	}{
		{owner: "zpotify", res: "cache"},
		{owner: "My App", res: "Cache_DB.01"},
		{owner: strings.Repeat("VeryLongAppName_", 6), res: strings.Repeat("HugeResourceName-", 5)},
		{owner: "Мой Проект", res: "Кэш.Данные"}, //nolint:asciicheck
		{owner: "123app", res: "9cache"},
		{owner: "!!!", res: "???"},
		{owner: "", res: ""},
	}

	for _, tc := range cases {
		got := deterministicResourceBareName(tc.owner, tc.res)
		require.Equal(t, got, deterministicResourceBareName(tc.owner, tc.res), "must be deterministic")
		require.GreaterOrEqual(t, len(got), 2)
		require.LessOrEqual(t, len(got), 32)
		require.Regexp(t, bareNamePattern, got)
		require.NoError(t, domain.ValidateInstanceName(got))

		redisFull, err := domain.RedisServiceName(got)
		require.NoError(t, err)
		require.Equal(t, labels.RedisNamePrefix+got, redisFull)

		_, chFull, err := domain.NormalizeClickhouseName(got)
		require.NoError(t, err)
		require.Equal(t, labels.ClickhouseNamePrefix+got, chFull)
	}

	longPrefix := strings.Repeat("a", 80)
	nameA := deterministicResourceBareName("app", longPrefix+"-one")
	nameB := deterministicResourceBareName("app", longPrefix+"-two")
	require.NotEqual(t, nameA, nameB, "different long names sharing a prefix must not collide")

	require.NotEqual(
		t,
		deterministicResourceBareName("a", "b-c"),
		deterministicResourceBareName("a-b", "c"),
		"ambiguous slug joins must differ by hash",
	)

	require.Len(t, deterministicResourceBareName("App", "Cache"), len(deterministicResourceBareName("App", "Cache")))
	require.Regexp(t, `-[0-9a-f]{6}$`, deterministicResourceBareName("App", "Cache"))
}

func TestIsResourceRootContainerLabelRules(t *testing.T) {
	redisSvc := "redis_" + deterministicResourceBareName("app", "cache")

	require.True(t, isResourceRootContainer(map[string]string{
		labels.VervServiceLabel:   redisSvc,
		labels.RedisInstanceLabel: redisSvc,
	}, redisSvc, domain.RedisResourceType))

	require.False(t, isResourceRootContainer(map[string]string{
		labels.VervServiceLabel:   redisSvc + "_other",
		labels.RedisInstanceLabel: redisSvc + "_other",
	}, redisSvc, domain.RedisResourceType), "mismatched VERV_SERVICE label must not match")

	require.False(t, isResourceRootContainer(map[string]string{
		labels.VervServiceLabel:   redisSvc,
		labels.RedisInstanceLabel: "",
	}, redisSvc, domain.RedisResourceType), "empty engine instance label must not match")

	require.False(t, isResourceRootContainer(map[string]string{
		labels.VervServiceLabel:   redisSvc,
		labels.RedisInstanceLabel: redisSvc,
		labels.RedisSentinelLabel: redisSvc,
	}, redisSvc, domain.RedisResourceType), "sentinel container must not match root")

	require.False(t, isResourceRootContainer(map[string]string{
		labels.VervServiceLabel:   redisSvc,
		labels.RedisInstanceLabel: redisSvc,
		labels.Sidecar:            sidecarLabelEnabled,
	}, redisSvc, domain.RedisResourceType), "sidecar container must not match root")

	chSvc := labels.ClickhouseNamePrefix + deterministicResourceBareName("app", "analytics")
	require.True(t, isResourceRootContainer(map[string]string{
		labels.VervServiceLabel:        chSvc,
		labels.ClickhouseInstanceLabel: chSvc,
	}, chSvc, domain.ClickhouseDescriptorName))
}

func TestCreateDeployFromVervonomicon_UnsupportedResourcesLogOnly(t *testing.T) {
	resourcesYAML := `- name: pg
  type: postgres
  box: small
- name: data
  type: local_volume
  container_path: /data
- name: web
  type: nginx
  box: small
`
	h := newDeclarativeDeployHarness(t, resourcesYAML, "", matreshka.AppConfig{})

	err := h.deploy(context.Background())
	require.NoError(t, err)
	require.Equal(t, 0, h.tasks.enqueueCalls)
	require.Empty(t, h.redisCreds.names)
	require.Empty(t, h.chCreds.names)
	require.Equal(t, 0, h.upsertCalls)

	deployed := h.requireDeployedRequest(t)
	require.NotContains(t, deployed.GetEnv(), redisEnvHostKey)
	require.NotContains(t, deployed.GetEnv(), clickhouseEnvURL)
}

func TestCreateDeployFromVervonomicon_ExternalAlreadyConnected(t *testing.T) {
	t.Run("redis external data_sources host", func(t *testing.T) {
		cfg := matreshka.AppConfig{
			DataSources: matreshka.DataSources{
				&resources.Redis{Name: "redis", Host: "redis.external.internal"},
			},
		}
		h := newDeclarativeDeployHarness(t, "- name: cache\n  type: redis\n  binds_to: data_sources.redis\n", "", cfg)

		err := h.deploy(context.Background())
		require.NoError(t, err)
		require.Equal(t, 0, h.tasks.enqueueCalls)
		require.Empty(t, h.redisCreds.names)

		deployed := h.requireDeployedRequest(t)
		require.NotContains(t, deployed.GetEnv(), redisEnvHostKey)
		require.NotContains(t, deployed.GetEnv(), redisEnvPwdKey)
	})

	t.Run("redis placeholder host is not external", func(t *testing.T) {
		cfg := matreshka.AppConfig{
			DataSources: matreshka.DataSources{
				&resources.Redis{Name: "redis", Host: "127.0.0.1"},
			},
		}
		h := newDeclarativeDeployHarness(t, "- name: cache\n  type: redis\n  binds_to: data_sources.redis\n", "", cfg)

		h.lookup.exists = func(call int, _, _, _ string) bool { return call > 1 }

		bare := deterministicResourceBareName(testOwnerService, "cache")

		h.redisCreds.resp = &velez_api.GetRedisInstanceCredentials_Response{
			InternalEndpoint: labels.RedisNamePrefix + bare + ":6379",
			AdminPassword:    "pw",
		}

		err := h.deploy(context.Background())
		require.NoError(t, err)
		require.Equal(t, 1, h.tasks.enqueueCalls)
	})

	t.Run("clickhouse external CLICKHOUSE_URL in app env", func(t *testing.T) {
		appEnv := "  env:\n    CLICKHOUSE_URL: \"http://ch.external.internal:8123\"\n"
		h := newDeclarativeDeployHarness(t, "- name: ch\n  type: clickhouse\n", appEnv, matreshka.AppConfig{})

		err := h.deploy(context.Background())
		require.NoError(t, err)
		require.Equal(t, 0, h.tasks.enqueueCalls)

		deployed := h.requireDeployedRequest(t)
		require.Equal(t, "http://ch.external.internal:8123", deployed.GetEnv()[clickhouseEnvURL])
		require.NotContains(t, deployed.GetEnv(), clickhouseEnvUser)
		require.NotContains(t, deployed.GetEnv(), clickhouseEnvPassword)
	})

	t.Run("clickhouse lowercase clickhouse_url in app env", func(t *testing.T) {
		appEnv := "  env:\n    clickhouse_url: \"http://ch.external.internal:8123\"\n"
		h := newDeclarativeDeployHarness(t, "- name: ch\n  type: clickhouse\n", appEnv, matreshka.AppConfig{})

		err := h.deploy(context.Background())
		require.NoError(t, err)
		require.Equal(t, 0, h.tasks.enqueueCalls)
	})

	t.Run("clickhouse placeholder CLICKHOUSE_URL provisions", func(t *testing.T) {
		appEnv := "  env:\n    CLICKHOUSE_URL: \"http://localhost:8123\"\n"
		h := newDeclarativeDeployHarness(t, "- name: ch\n  type: clickhouse\n", appEnv, matreshka.AppConfig{})

		h.lookup.exists = func(call int, _, _, _ string) bool { return call > 1 }
		h.chCreds.resp = &velez_api.GetClickhouseInstanceCredentials_Response{
			InternalHttpUrl: "http://ch_host:8123",
			AdminUsername:   domain.ClickhouseAdminUserDefault,
			AdminPassword:   "pw",
		}

		err := h.deploy(context.Background())
		require.NoError(t, err)
		require.Equal(t, 1, h.tasks.enqueueCalls)
	})

	t.Run("clickhouse external url in matreshka environment variables", func(t *testing.T) {
		cfg := matreshka.AppConfig{
			Environment: matreshka.Environment{
				environmentVar("clickhouse_url", "http://ch.matreshka.internal:8123"),
			},
		}
		h := newDeclarativeDeployHarness(t, "- name: ch\n  type: clickhouse\n", "", cfg)

		err := h.deploy(context.Background())
		require.NoError(t, err)
		require.Equal(t, 0, h.tasks.enqueueCalls)

		deployed := h.requireDeployedRequest(t)
		require.NotContains(t, deployed.GetEnv(), clickhouseEnvPassword)
	})
}

func TestCreateDeployFromVervonomicon_ProvisionRedisInjectsEnvAndNetwork(t *testing.T) {
	h := newDeclarativeDeployHarness(
		t,
		"- name: cache\n  type: redis\n  box: medium\n  binds_to: data_sources.redis\n",
		"  env:\n    EXISTING_FLAG: \"1\"\n",
		matreshka.AppConfig{},
	)

	bare := deterministicResourceBareName(testOwnerService, "cache")
	fullName := labels.RedisNamePrefix + bare

	h.lookup.exists = func(call int, _, _, _ string) bool {
		return call > 1
	}

	h.tasks.enqueueFunc = func(
		_ context.Context, entityID, action string, payload any,
	) (tasks_queries.VelezTask, error) {
		require.Equal(t, fullName, entityID)
		require.Equal(t, jobs.CreateRedisInstanceAction, action)

		typed, ok := payload.(*velez_api.CreateRedisInstanceTaskPayload)
		require.True(t, ok)
		require.Equal(t, bare, typed.GetRequest().GetName())
		require.Equal(t, "staging", typed.GetRequest().GetEnvironment())
		require.Equal(t, "medium", typed.GetRequest().GetBox())
		require.Equal(t, testOwnerService, typed.GetRequest().GetOwnerService())
		require.False(t, typed.GetRequest().GetIsPortPublished())

		return tasks_queries.VelezTask{ID: 50, Status: tasks_queries.VelezTaskStatusPENDING}, nil
	}

	h.tasks.watchFunc = func(
		_ context.Context, _, _ string, afterTaskID int64,
	) <-chan tasks_queries.VelezTask {
		return taskStream(
			tasks_queries.VelezTask{ID: afterTaskID, Status: tasks_queries.VelezTaskStatusDONE},
			tasks_queries.VelezTask{ID: afterTaskID + 1, Status: tasks_queries.VelezTaskStatusRUNNING},
			tasks_queries.VelezTask{ID: afterTaskID + 1, Status: tasks_queries.VelezTaskStatusDONE},
		)
	}

	h.redisCreds.resp = &velez_api.GetRedisInstanceCredentials_Response{
		CurrentMasterEndpoint: fullName + ":6379",
		InternalEndpoint:      fullName + ":6379",
		AdminPassword:         "redis-secret-pw",
	}

	err := h.deploy(context.Background())
	require.NoError(t, err)
	require.Equal(t, 1, h.tasks.watchCalls)
	require.Equal(t, []int64{49}, h.tasks.afterTaskIDs)
	require.Equal(t, []string{fullName}, h.redisCreds.names)

	deployed := h.requireDeployedRequest(t)
	require.Equal(t, fullName, deployed.GetEnv()[redisEnvHostKey])
	require.Equal(t, "6379", deployed.GetEnv()[redisEnvPortKey])
	require.Equal(t, "redis-secret-pw", deployed.GetEnv()[redisEnvPwdKey])
	require.NotContains(t, deployed.GetEnv(), "DATA-SOURCES_REDIS_USER")
	require.Equal(t, "1", deployed.GetEnv()["EXISTING_FLAG"])

	requireNetworkBound(t, deployed, testOwnerService)

	require.Equal(t, 1, h.upsertCalls)
	require.Equal(t, []string{testOwnerService}, h.upsertOwners)
	require.Equal(t, []string{fullName}, h.upsertNames)
	require.Equal(t, []string{domain.RedisResourceType}, h.upsertTypes)
}

func TestCreateDeployFromVervonomicon_RedisLoopbackMasterFallsBackToInternalEndpoint(t *testing.T) {
	h := newDeclarativeDeployHarness(t, "- name: cache\n  type: redis\n", "", matreshka.AppConfig{})

	h.lookup.exists = func(_ int, _, _, _ string) bool { return true }

	bare := deterministicResourceBareName(testOwnerService, "cache")
	fullName := labels.RedisNamePrefix + bare

	h.redisCreds.resp = &velez_api.GetRedisInstanceCredentials_Response{
		CurrentMasterEndpoint: "127.0.0.1:6379",
		InternalEndpoint:      "http://" + fullName + ":6379/",
		AdminPassword:         "pw",
	}

	err := h.deploy(context.Background())
	require.NoError(t, err)
	require.Equal(t, 0, h.tasks.enqueueCalls, "Velez-owned existing instance must not be enqueued")

	deployed := h.requireDeployedRequest(t)
	require.Equal(t, fullName, deployed.GetEnv()[redisEnvHostKey])
	require.Equal(t, "6379", deployed.GetEnv()[redisEnvPortKey])
}

func TestCreateDeployFromVervonomicon_ProvisionClickhouseInjectsEnvAndNetwork(t *testing.T) {
	h := newDeclarativeDeployHarness(t, "- name: analytics\n  type: clickhouse\n", "", matreshka.AppConfig{})

	h.lookup.exists = func(call int, _, _, _ string) bool { return call > 1 }

	bare := deterministicResourceBareName(testOwnerService, "analytics")
	fullName := labels.ClickhouseNamePrefix + bare

	h.tasks.enqueueFunc = func(
		_ context.Context, entityID, action string, payload any,
	) (tasks_queries.VelezTask, error) {
		require.Equal(t, fullName, entityID)
		require.Equal(t, jobs.CreateClickhouseInstanceAction, action)

		typed, ok := payload.(*velez_api.CreateClickhouseInstanceTaskPayload)
		require.True(t, ok)
		require.Equal(t, bare, typed.GetRequest().GetName())
		require.Equal(t, "staging", typed.GetRequest().GetEnvironment())
		require.Empty(t, typed.GetRequest().GetBox())
		require.Equal(t, domain.ClickhouseAdminUserDefault, typed.GetRequest().GetAdminUsername())
		require.False(t, typed.GetRequest().GetIsPortPublished())

		return tasks_queries.VelezTask{ID: 7, Status: tasks_queries.VelezTaskStatusPENDING}, nil
	}

	h.tasks.watchFunc = func(
		_ context.Context, _, _ string, afterTaskID int64,
	) <-chan tasks_queries.VelezTask {
		require.Equal(t, int64(6), afterTaskID)

		return taskStream(tasks_queries.VelezTask{ID: 7, Status: tasks_queries.VelezTaskStatusDONE})
	}

	h.chCreds.resp = &velez_api.GetClickhouseInstanceCredentials_Response{
		InternalHttpUrl: "http://" + fullName + ":8123/",
		AdminUsername:   domain.ClickhouseAdminUserDefault,
		AdminPassword:   "ch-secret-pw",
	}

	err := h.deploy(context.Background())
	require.NoError(t, err)
	require.Equal(t, 2, h.lookup.calls, "lookup checked before and after create")
	require.Len(t, h.chCreds.names, 1)

	deployed := h.requireDeployedRequest(t)
	require.Equal(t, "http://"+fullName+":8123", deployed.GetEnv()[clickhouseEnvURL])
	require.Equal(t, "default", deployed.GetEnv()[clickhouseEnvUser])
	require.Equal(t, "ch-secret-pw", deployed.GetEnv()[clickhouseEnvPassword])

	requireNetworkBound(t, deployed, testOwnerService)
	require.Equal(t, []string{domain.ClickhouseDescriptorName}, h.upsertTypes)
	require.Equal(t, []string{fullName}, h.upsertNames)
}

func TestClickhouseInternalURLFallsBackWhenLoopback(t *testing.T) {
	fullName := "clickhouse_abc"
	require.Equal(t, "http://"+fullName+":8123", clickhouseInternalURL("http://127.0.0.1:49152/", fullName))
	require.Equal(t, "http://"+fullName+":8123", clickhouseInternalURL("", fullName))
}

func TestCreateDeployFromVervonomicon_FailedTaskAbortsBeforeCreateNewDeploy(t *testing.T) {
	h := newDeclarativeDeployHarness(t, "- name: cache\n  type: redis\n", "", matreshka.AppConfig{})

	h.tasks.watchFunc = func(
		_ context.Context, _, _ string, afterTaskID int64,
	) <-chan tasks_queries.VelezTask {
		return taskStream(tasks_queries.VelezTask{
			ID:     afterTaskID + 1,
			Status: tasks_queries.VelezTaskStatusFAILED,
			Error:  sql.NullString{String: "redis sentinel did not converge", Valid: true},
		})
	}

	err := h.deploy(context.Background())
	require.Error(t, err)
	require.Contains(t, err.Error(), "redis sentinel did not converge")
	require.Contains(t, err.Error(), "error reconciling redis resource")
	require.Equal(t, 0, h.services.upsertServiceCalls, "CreateNewDeploy must not be entered on FAILED task")
	require.Equal(t, 0, h.deployments.createSpecificationCalls)
	require.Empty(t, h.redisCreds.names)
}

func TestCreateDeployFromVervonomicon_TimeoutAbortsBeforeCreateNewDeploy(t *testing.T) {
	h := newDeclarativeDeployHarness(t, "- name: cache\n  type: redis\n", "", matreshka.AppConfig{})

	h.service.resourceProvisionTimeout = 20 * time.Millisecond
	h.tasks.watchFunc = func(
		ctx context.Context, _, _ string, afterTaskID int64,
	) <-chan tasks_queries.VelezTask {
		ch := make(chan tasks_queries.VelezTask, 1)
		ch <- tasks_queries.VelezTask{ID: afterTaskID + 1, Status: tasks_queries.VelezTaskStatusRUNNING}

		go func() {
			<-ctx.Done()
			close(ch)
		}()

		return ch
	}

	err := h.deploy(context.Background())
	require.Error(t, err)
	require.True(t, errors.Is(err, context.DeadlineExceeded), "expected wrapped deadline error, got %v", err)
	require.Equal(t, 0, h.services.upsertServiceCalls)
	require.Equal(t, 0, h.deployments.createSpecificationCalls)
}

func TestCreateDeployFromVervonomicon_ParentCancelAbortsBeforeCreateNewDeploy(t *testing.T) {
	h := newDeclarativeDeployHarness(t, "- name: analytics\n  type: clickhouse\n", "", matreshka.AppConfig{})

	h.tasks.watchFunc = func(
		ctx context.Context, _, _ string, _ int64,
	) <-chan tasks_queries.VelezTask {
		ch := make(chan tasks_queries.VelezTask)

		go func() {
			<-ctx.Done()
			close(ch)
		}()

		return ch
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	err := h.deploy(ctx)
	require.Error(t, err)
	require.Equal(t, 0, h.services.upsertServiceCalls)
	require.Equal(t, 0, h.deployments.createSpecificationCalls)
}

func TestWaitDeclarativeResourceTask_StaleDoneNeverSucceedsCurrentTask(t *testing.T) {
	t.Run("stale done followed by target done", func(t *testing.T) {
		engine := &stubTaskEngine{
			watchFunc: func(
				_ context.Context, _, _ string, afterTaskID int64,
			) <-chan tasks_queries.VelezTask {
				return taskStream(
					tasks_queries.VelezTask{ID: afterTaskID, Status: tasks_queries.VelezTaskStatusDONE},
					tasks_queries.VelezTask{ID: afterTaskID + 1, Status: tasks_queries.VelezTaskStatusDONE},
				)
			},
		}

		err := waitDeclarativeResourceTask(context.Background(), engine, "redis_x", "act", 42, time.Second)
		require.NoError(t, err)
		require.Equal(t, []int64{41}, engine.afterTaskIDs)
	})

	t.Run("only stale done then closed stream fails closed", func(t *testing.T) {
		engine := &stubTaskEngine{
			watchFunc: func(
				_ context.Context, _, _ string, afterTaskID int64,
			) <-chan tasks_queries.VelezTask {
				return taskStream(tasks_queries.VelezTask{
					ID:     afterTaskID,
					Status: tasks_queries.VelezTaskStatusDONE,
				})
			},
		}

		err := waitDeclarativeResourceTask(context.Background(), engine, "redis_x", "act", 42, time.Second)
		require.Error(t, err)
		require.True(t, rerrors.Is(err, user_errors.ErrDeployWatchClosed))
	})
}

func TestCreateDeployFromVervonomicon_UpsertResourceErrorIsNonFatal(t *testing.T) {
	h := newDeclarativeDeployHarness(t, "- name: cache\n  type: redis\n", "", matreshka.AppConfig{})

	h.lookup.exists = func(_ int, _, _, _ string) bool { return true }

	fullName := labels.RedisNamePrefix + deterministicResourceBareName(testOwnerService, "cache")

	h.redisCreds.resp = &velez_api.GetRedisInstanceCredentials_Response{
		InternalEndpoint: fullName + ":6379",
		AdminPassword:    "pw",
	}
	h.serviceRes.upsertFunc = func(_ context.Context, _, _, _ string) error {
		return user_errors.New("upsert failed in test")
	}

	err := h.deploy(context.Background())
	require.NoError(t, err)

	deployed := h.requireDeployedRequest(t)
	require.Equal(t, fullName, deployed.GetEnv()[redisEnvHostKey])
}

func TestCreateDeployFromVervonomicon_MissingContainerAfterDoneAborts(t *testing.T) {
	h := newDeclarativeDeployHarness(t, "- name: cache\n  type: redis\n", "", matreshka.AppConfig{})

	h.lookup.exists = func(_ int, _, _, _ string) bool { return false }

	err := h.deploy(context.Background())
	require.Error(t, err)
	require.Equal(t, 0, h.deployments.createSpecificationCalls)
	require.Empty(t, h.redisCreds.names)
}

func TestCreateDeployFromVervonomicon_CredentialsErrorAbortsWithoutSecretLeak(t *testing.T) {
	const secretPw = "super-secret-redis-credential-XYZ"

	h := newDeclarativeDeployHarness(t, "- name: cache\n  type: redis\n", "", matreshka.AppConfig{})

	h.lookup.exists = func(_ int, _, _, _ string) bool { return true }
	h.redisCreds.resp = &velez_api.GetRedisInstanceCredentials_Response{
		InternalEndpoint: "redis_x:6379",
		AdminPassword:    "",
	}

	var logBuf strings.Builder

	ctx := captureZerologContext(t, &logBuf)

	err := h.deploy(ctx)
	require.Error(t, err)
	require.NotContains(t, err.Error(), secretPw)
	require.NotContains(t, logBuf.String(), secretPw)
	require.Equal(t, 0, h.deployments.createSpecificationCalls)
}

func TestCreateDeployFromVervonomicon_NoPasswordsInLogs(t *testing.T) {
	const (
		redisPw = "redis-pw-super-secret-123"
		chPw    = "ch-pw-super-secret-456"
	)

	resourcesYAML := "- name: cache\n  type: redis\n- name: ch\n  type: clickhouse\n"
	h := newDeclarativeDeployHarness(t, resourcesYAML, "", matreshka.AppConfig{})

	h.lookup.exists = func(call int, _, _, _ string) bool { return call%2 == 0 }

	h.redisCreds.resp = &velez_api.GetRedisInstanceCredentials_Response{
		InternalEndpoint: "redis_host:6379",
		AdminPassword:    redisPw,
	}
	h.chCreds.resp = &velez_api.GetClickhouseInstanceCredentials_Response{
		InternalHttpUrl: "http://ch_host:8123",
		AdminUsername:   domain.ClickhouseAdminUserDefault,
		AdminPassword:   chPw,
	}

	var logBuf strings.Builder

	ctx := captureZerologContext(t, &logBuf)

	origLogger := log.Logger

	log.Logger = zerolog.New(&logBuf)

	defer func() { log.Logger = origLogger }()

	err := h.deploy(ctx)
	require.NoError(t, err)

	logged := logBuf.String()
	require.NotEmpty(t, logged)
	require.Contains(t, logged, outcomeProvisioned)
	require.NotContains(t, logged, redisPw)
	require.NotContains(t, logged, chPw)
	require.NotContains(t, logged, redisEnvPwdKey)
}

func TestDeployVervonomiconDescriptorEnvMapNotMutated(t *testing.T) {
	appEnv := "  env:\n    STABLE: \"yes\"\n"
	h := newDeclarativeDeployHarness(t, "- name: cache\n  type: redis\n", appEnv, matreshka.AppConfig{})

	h.lookup.exists = func(_ int, _, _, _ string) bool { return true }

	fullName := labels.RedisNamePrefix + deterministicResourceBareName(testOwnerService, "cache")

	h.redisCreds.resp = &velez_api.GetRedisInstanceCredentials_Response{
		InternalEndpoint: fullName + ":6379",
		AdminPassword:    "pw-secret",
	}

	require.NoError(t, h.deploy(context.Background()))

	deployed := h.requireDeployedRequest(t)
	require.Equal(t, "yes", deployed.GetEnv()["STABLE"])
	require.Equal(t, "pw-secret", deployed.GetEnv()[redisEnvPwdKey])
}

func requireNetworkBound(t *testing.T, request *velez_api.CreateSmerd_Request, alias string) {
	t.Helper()

	var found *velez_api.NetworkBind

	for _, bind := range request.GetSettings().GetNetwork() {
		if bind.GetNetworkName() == env.VervNetwork {
			found = bind

			break
		}
	}

	require.NotNil(t, found, "verv network must be attached")

	hasAlias := false

	for _, a := range found.GetAliases() {
		if a == alias {
			hasAlias = true
		}
	}

	require.True(t, hasAlias, "app network bind must carry service alias")
}

func captureZerologContext(t *testing.T, buf *strings.Builder) context.Context {
	t.Helper()

	logger := zerolog.New(buf)
	ctx := logger.WithContext(context.Background())

	return ctx
}

func environmentVar(name, value string) *environment.Variable {
	return environment.MustNewVariable(name, value)
}
