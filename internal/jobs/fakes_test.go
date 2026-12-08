package jobs

import (
	"archive/tar"
	"bytes"
	"context"
	"database/sql"
	"io"
	"io/fs"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/docker/api/types/volume"
	"github.com/docker/docker/client"
	v1 "github.com/opencontainers/image-spec/specs-go/v1"
	"go.redsock.ru/evon"
	"go.redsock.ru/rerrors"
	"go.vervstack.ru/makosh/pkg/makosh_be"
	"go.vervstack.ru/matreshka/pkg/matreshka"
	"google.golang.org/grpc"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/clients/node_clients/local_state"
	"go.vervstack.ru/Velez/internal/clients/node_clients/ports"
	"go.vervstack.ru/Velez/internal/clients/node_clients/runtime_policy"
	"go.vervstack.ru/Velez/internal/clients/node_clients/transfer_io"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/storage"
	"go.vervstack.ru/Velez/internal/storage/environments"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/deployments_queries"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/jobs_queries"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/plugins_queries"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/tasks_queries"
	"go.vervstack.ru/Velez/internal/storage/wakeup"
)

// fakeTasksStorage and fakeJobsStorage are minimal in-memory implementations
// of storage.TasksStorage/storage.JobsStorage, following this repo's existing
// convention of hand-written test fakes (see verv_services/list_test.go)
// rather than generated mocks, for the small Querier interfaces here.

type fakeTasksStorage struct {
	mu     sync.Mutex
	nextID int64
	byID   map[int64]tasks_queries.VelezTask

	created     *wakeup.Broadcaster
	subscribers atomic.Int32
}

func newFakeTasksStorage() *fakeTasksStorage {
	return &fakeTasksStorage{
		byID:    make(map[int64]tasks_queries.VelezTask),
		created: wakeup.New(),
	}
}

func (f *fakeTasksStorage) NotifyTaskCreated(_ context.Context) error {
	f.created.Notify()

	return nil
}

func (f *fakeTasksStorage) SubscribeTaskCreated(ctx context.Context) <-chan struct{} {
	f.subscribers.Add(1)

	return f.created.Subscribe(ctx)
}

func (f *fakeTasksStorage) CreateTask(
	_ context.Context, arg tasks_queries.CreateTaskParams,
) (tasks_queries.VelezTask, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	for _, t := range f.byID {
		isInFlight := t.Status == tasks_queries.VelezTaskStatusPENDING || t.Status == tasks_queries.VelezTaskStatusRUNNING

		if t.EntityID == arg.EntityID && t.Action == arg.Action && isInFlight {
			return tasks_queries.VelezTask{}, sql.ErrNoRows
		}
	}

	f.nextID++

	task := tasks_queries.VelezTask{
		ID:        f.nextID,
		EntityID:  arg.EntityID,
		Action:    arg.Action,
		Status:    tasks_queries.VelezTaskStatusPENDING,
		Context:   arg.Context,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	f.byID[task.ID] = task

	return task, nil
}

func (f *fakeTasksStorage) GetTaskByEntityAction(
	_ context.Context, arg tasks_queries.GetTaskByEntityActionParams,
) (tasks_queries.VelezTask, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	var newest tasks_queries.VelezTask

	isFound := false

	for _, t := range f.byID {
		if t.EntityID == arg.EntityID && t.Action == arg.Action && (!isFound || t.ID > newest.ID) {
			newest = t
			isFound = true
		}
	}

	if !isFound {
		return tasks_queries.VelezTask{}, sql.ErrNoRows
	}

	return newest, nil
}

func (f *fakeTasksStorage) GetTaskById(_ context.Context, id int64) (tasks_queries.VelezTask, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	t, ok := f.byID[id]
	if !ok {
		return tasks_queries.VelezTask{}, sql.ErrNoRows
	}

	return t, nil
}

func (f *fakeTasksStorage) ListProvisioningTasks(
	_ context.Context, _ tasks_queries.ListProvisioningTasksParams,
) ([]tasks_queries.VelezTask, error) {
	return nil, nil
}

func (f *fakeTasksStorage) DeleteTask(_ context.Context, _ int64) error {
	return nil
}

func (f *fakeTasksStorage) ClaimTask(
	_ context.Context, arg tasks_queries.ClaimTaskParams,
) (tasks_queries.VelezTask, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	staleThreshold := arg.ClaimedAt.Time

	for id, t := range f.byID {
		claimable := t.Status == tasks_queries.VelezTaskStatusPENDING ||
			(t.Status == tasks_queries.VelezTaskStatusRUNNING && t.ClaimedAt.Valid && t.ClaimedAt.Time.Before(staleThreshold))

		if !claimable {
			continue
		}

		t.Status = tasks_queries.VelezTaskStatusRUNNING
		t.ClaimedAt = sql.NullTime{Time: time.Now(), Valid: true}
		t.ClaimedBy = arg.ClaimedBy
		t.UpdatedAt = time.Now()
		f.byID[id] = t

		return t, nil
	}

	return tasks_queries.VelezTask{}, sql.ErrNoRows
}

func (f *fakeTasksStorage) UpdateTaskContext(_ context.Context, arg tasks_queries.UpdateTaskContextParams) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	t, ok := f.byID[arg.ID]
	if !ok {
		return sql.ErrNoRows
	}

	t.Context = arg.Context
	t.UpdatedAt = time.Now()
	f.byID[arg.ID] = t

	return nil
}

func (f *fakeTasksStorage) RenewTaskClaim(_ context.Context, arg tasks_queries.RenewTaskClaimParams) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	t, ok := f.byID[arg.ID]
	if !ok || t.Status != tasks_queries.VelezTaskStatusRUNNING || t.ClaimedBy != arg.ClaimedBy {
		return nil
	}

	t.ClaimedAt = sql.NullTime{Time: time.Now(), Valid: true}
	f.byID[arg.ID] = t

	return nil
}

func (f *fakeTasksStorage) FinishTask(_ context.Context, arg tasks_queries.FinishTaskParams) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	t, ok := f.byID[arg.ID]
	if !ok {
		return sql.ErrNoRows
	}

	t.Status = arg.Status
	t.Error = arg.Error
	t.UpdatedAt = time.Now()
	f.byID[arg.ID] = t

	return nil
}

func (f *fakeTasksStorage) EvictFinished(_ context.Context, _ time.Time) ([]int64, error) {
	return nil, nil
}

func (f *fakeTasksStorage) WithTx(_ *sql.Tx) *tasks_queries.Queries {
	return nil
}

func (f *fakeTasksStorage) get(id int64) tasks_queries.VelezTask {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.byID[id]
}

type fakeJobsStorage struct {
	mu   sync.Mutex
	rows map[string]jobs_queries.VelezJob
}

func newFakeJobsStorage() *fakeJobsStorage {
	return &fakeJobsStorage{rows: make(map[string]jobs_queries.VelezJob)}
}

func jobKey(taskID int64, jobName string) string {
	return strconv.FormatInt(taskID, 10) + "@" + jobName
}

func (f *fakeJobsStorage) GetJob(_ context.Context, arg jobs_queries.GetJobParams) (jobs_queries.VelezJob, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	row, ok := f.rows[jobKey(arg.TaskID, arg.JobName)]
	if !ok {
		return jobs_queries.VelezJob{}, sql.ErrNoRows
	}

	return row, nil
}

func (f *fakeJobsStorage) CreateRunningJob(
	_ context.Context, arg jobs_queries.CreateRunningJobParams,
) (jobs_queries.VelezJob, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	key := jobKey(arg.TaskID, arg.JobName)
	if _, ok := f.rows[key]; ok {
		return jobs_queries.VelezJob{}, sql.ErrNoRows
	}

	row := jobs_queries.VelezJob{
		TaskID:    arg.TaskID,
		JobName:   arg.JobName,
		Status:    jobs_queries.VelezJobStatusRUNNING,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	f.rows[key] = row

	return row, nil
}

func (f *fakeJobsStorage) DeleteJobsByTask(_ context.Context, _ int64) error {
	return nil
}

func (f *fakeJobsStorage) FinishJob(_ context.Context, arg jobs_queries.FinishJobParams) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	key := jobKey(arg.TaskID, arg.JobName)

	row, ok := f.rows[key]
	if !ok {
		return sql.ErrNoRows
	}

	row.Status = arg.Status
	row.Error = arg.Error
	row.UpdatedAt = time.Now()
	f.rows[key] = row

	return nil
}

func (f *fakeJobsStorage) ListJobsByTask(_ context.Context, taskID int64) ([]jobs_queries.VelezJob, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	out := make([]jobs_queries.VelezJob, 0)

	for _, row := range f.rows {
		if row.TaskID == taskID {
			out = append(out, row)
		}
	}

	return out, nil
}

func (f *fakeJobsStorage) WithTx(_ *sql.Tx) *jobs_queries.Queries {
	return nil
}

func (f *fakeJobsStorage) seedDone(taskID int64, jobName string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.rows[jobKey(taskID, jobName)] = jobs_queries.VelezJob{
		TaskID:  taskID,
		JobName: jobName,
		Status:  jobs_queries.VelezJobStatusDONE,
	}
}

// fakeServicesStorage is a minimal in-memory implementation of
// storage.ServicesStorage for exercising create_service jobs without a
// database.
type fakeServicesStorage struct {
	mu       sync.Mutex
	upserted []string

	upsertErr error

	// ids assigns each upserted name a stable, sequential id the first time
	// it's upserted - mirrors a real ON CONFLICT DO UPDATE upsert keeping the
	// same row id across repeated calls, which registerPluginJob's tests rely
	// on (UpsertService then GetByName must observe the same id).
	ids    map[string]int64
	nextID int64
}

func newFakeServicesStorage() *fakeServicesStorage {
	return &fakeServicesStorage{ids: make(map[string]int64)}
}

func (f *fakeServicesStorage) GetByName(_ context.Context, name string) (domain.Service, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if slices.Contains(f.upserted, name) {
		svc := domain.Service{
			ID:              f.ids[name],
			ServiceBaseInfo: domain.ServiceBaseInfo{Name: name},
		}

		return svc, nil
	}

	return domain.Service{}, sql.ErrNoRows
}

func (f *fakeServicesStorage) UpsertService(_ context.Context, name string, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.upsertErr != nil {
		return f.upsertErr
	}

	f.upserted = append(f.upserted, name)

	if _, ok := f.ids[name]; !ok {
		f.nextID++

		f.ids[name] = f.nextID
	}

	return nil
}

func (f *fakeServicesStorage) List(_ context.Context, _ domain.ListServicesReq) (domain.ServiceList, error) {
	return domain.ServiceList{}, nil
}

func (f *fakeServicesStorage) Delete(_ context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	for i, n := range f.upserted {
		if n == name {
			f.upserted = append(f.upserted[:i], f.upserted[i+1:]...)

			break
		}
	}

	return nil
}

// fakeDocker is a minimal in-memory implementation of node_clients.Docker
// for exercising assemble_config's Docker-touching jobs without a real
// Docker daemon. Only the methods those jobs actually call
// (PullImage/ContainerCreate/Remove) are configurable; the rest return zero
// values since the jobs under test never invoke them.
type fakeDocker struct {
	mu sync.Mutex

	pullImageResp image.InspectResponse
	pullImageErr  error

	containerCreateResp container.CreateResponse
	// containerCreateSuffixes records the environment suffix each
	// ContainerCreate call was made with, so tests can assert environment
	// threading.
	containerCreateSuffixes []string
	containerCreateErr      error

	removeErr        error
	removeCalledWith []string

	listOccupiedPortsResp []uint32
	listOccupiedPortsErr  error

	execResp       []byte
	execErr        error
	execCalledWith []container.ExecOptions

	// listContainersResp/listContainersErr back ListContainers - used by
	// resolveCurrentContainer's (upgrade_smerd.go) suffix-aware fallback path
	// via fakeContainerRuntime.ListContainers.
	listContainersResp []container.Summary
	listContainersErr  error

	// clientAPI, if set via withClient, is returned by Client() instead of
	// nil - lets tests that need the raw Docker engine client (e.g. jobs
	// depending on a narrow client.APIClient slice like pauseAPI) inject a
	// fakeContainerAPI instead of hitting a nil dereference.
	clientAPI client.APIClient
}

func newFakeDocker() *fakeDocker {
	return &fakeDocker{}
}

func (f *fakeDocker) PullImage(_ context.Context, _ string) (image.InspectResponse, error) {
	return f.pullImageResp, f.pullImageErr
}

func (f *fakeDocker) Remove(_ context.Context, uuid string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.removeCalledWith = append(f.removeCalledWith, uuid)

	return f.removeErr
}

func (f *fakeDocker) Stop(_ context.Context, _ string) error {
	return nil
}

func (f *fakeDocker) Restart(_ context.Context, _ string) error {
	return nil
}

func (f *fakeDocker) ListContainers(
	_ context.Context, _ *velez_api.ListSmerds_Request, _ string,
) ([]container.Summary, error) {
	return f.listContainersResp, f.listContainersErr
}

func (f *fakeDocker) ListOccupiedPorts(_ context.Context) ([]uint32, error) {
	return f.listOccupiedPortsResp, f.listOccupiedPortsErr
}

func (f *fakeDocker) Exec(_ context.Context, _ string, opts container.ExecOptions) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.execCalledWith = append(f.execCalledWith, opts)

	return f.execResp, f.execErr
}

func (f *fakeDocker) IsContainerRunning(_ context.Context, _ string) (bool, bool, error) {
	return false, false, nil
}

func (f *fakeDocker) Client() client.APIClient {
	return f.clientAPI
}

func (f *fakeDocker) SetSettingsProvider(_ runtime_policy.SettingsProvider) {}

func (f *fakeDocker) Host() string {
	return ""
}

func (f *fakeDocker) ContainerCreate(
	_ context.Context, _ *container.Config, _ *container.HostConfig, _ *network.NetworkingConfig,
	_ *v1.Platform, _ string, suffix string,
) (container.CreateResponse, error) {
	f.mu.Lock()

	f.containerCreateSuffixes = append(f.containerCreateSuffixes, suffix)

	f.mu.Unlock()

	return f.containerCreateResp, f.containerCreateErr
}

func (f *fakeDocker) Stats(_ context.Context, _ string) (domain.ContainerStats, error) {
	return domain.ContainerStats{}, nil
}

// withClient sets the value Client() returns; see the clientAPI field's
// comment. Defaults to nil (existing behavior for every other job's tests).
func (f *fakeDocker) withClient(api client.APIClient) {
	f.clientAPI = api
}

// fakeRuntimeResolver is a container_runtime.RuntimeResolver that routes
// container creation/removal back into a node_clients.Docker, so jobs built
// on createContainerJob/dropContainerJob stay unit-testable without a Docker
// daemon.
//
// docker is typed as the node_clients.Docker interface rather than the
// concrete *fakeDocker so wrappers like selectiveFailDocker (which embeds
// *fakeDocker and overrides only Remove) can be plugged in too.
//
// It resolves the environment for real (environments.Resolve, the same
// function the production resolver uses) but deliberately does NOT reimplement
// labelBasedRuntime's name suffixing or label stamping - a fake that reproduced
// the logic under test would only assert itself. Those live in
// container_runtime's own unit tests and in tests/e2e.
type fakeRuntimeResolver struct {
	docker    node_clients.Docker
	envs      storage.EnvironmentsStorage
	runtimeEr error

	mu sync.Mutex
	// runtimes memoizes the *fakeContainerRuntime handed out per environment,
	// so a job that resolves the runtime more than once for the same
	// environment (e.g. renameContainerJob's Do then Rollback) observes the
	// same instance - and therefore the same renameCalledWith recording -
	// rather than a fresh, un-inspectable one each call.
	runtimes map[string]*fakeContainerRuntime

	// createNetworkErr is propagated to every fakeContainerRuntime this
	// resolver hands out - see fakeContainerRuntime.createNetworkErr.
	createNetworkErr error
}

// newFakeRuntimes builds a resolver over docker. envs may be nil, which
// resolves every default/empty environment to the empty suffix.
func newFakeRuntimes(docker node_clients.Docker, envs storage.EnvironmentsStorage) *fakeRuntimeResolver {
	return &fakeRuntimeResolver{
		docker: docker,
		envs:   envs,
	}
}

func (f *fakeRuntimeResolver) Runtime(
	ctx context.Context,
	environment string,
) (container_runtime.ContainerRuntime, error) {
	if f.runtimeEr != nil {
		return nil, f.runtimeEr
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	if rt, ok := f.runtimes[environment]; ok {
		return rt, nil
	}

	env, err := environments.Resolve(ctx, f.envs, environment)
	if err != nil {
		return nil, rerrors.Wrap(err, "error resolving environment")
	}

	rt := &fakeContainerRuntime{
		docker:           f.docker,
		suffix:           env.Suffix,
		createNetworkErr: f.createNetworkErr,
	}

	if f.runtimes == nil {
		f.runtimes = make(map[string]*fakeContainerRuntime)
	}

	f.runtimes[environment] = rt

	return rt, nil
}

var errNestedRuntimeNotFaked = rerrors.New("nested runtime is not faked")

func (f *fakeRuntimeResolver) NestedRuntime(
	context.Context, string, string,
) (container_runtime.ContainerRuntime, io.Closer, error) {
	return nil, nil, rerrors.Wrap(errNestedRuntimeNotFaked)
}

type fakeContainerRuntime struct {
	docker node_clients.Docker
	suffix string

	mu sync.Mutex

	renameErr error

	// createNetworkErr, when set, is what CreateNetwork returns - lets tests
	// exercise a prepare_verv_config network-create failure (and the
	// resulting rollback chain) without a real Docker daemon. See
	// fakeRuntimeResolver.createNetworkErr, which propagates this to every
	// fakeContainerRuntime it hands out.
	createNetworkErr error
}

func (f *fakeContainerRuntime) ContainerCreate(
	ctx context.Context,
	req container_runtime.ContainerCreateRequest,
) (container.CreateResponse, error) {
	var config *container.Config

	if req.Config != nil {
		config = req.Config.Config
	}

	var hostConfig *container.HostConfig

	if req.HostConfig != nil {
		hostConfig = req.HostConfig.HostConfig
	}

	var networkingConfig *network.NetworkingConfig

	if req.NetworkingConfig != nil {
		networkingConfig = req.NetworkingConfig.NetworkingConfig
	}

	resp, err := f.docker.ContainerCreate(
		ctx, config, hostConfig, networkingConfig, req.Platform, req.ContainerName, f.suffix)
	if err != nil {
		return resp, rerrors.Wrap(err, "error creating container")
	}

	return resp, nil
}

// ListContainers also backs resolveCurrentContainer's (upgrade_smerd.go)
// suffix-aware fallback lookup - see TestCaptureOldContainerJob_SuffixAwareLookup.
func (f *fakeContainerRuntime) ListContainers(
	ctx context.Context,
	req *velez_api.ListSmerds_Request,
) ([]container.Summary, error) {
	list, err := f.docker.ListContainers(ctx, req, f.suffix)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing containers")
	}

	return list, nil
}

// Remove delegates straight to the backing node_clients.Docker, deliberately
// NOT reimplementing labelBasedRuntime.Remove's (stubbed, unfixed) name
// resolution - see that method's doc comment and
// docs/container_runtimes/roadmap.md. dropContainerJob's unit tests
// (drop_smerd_test.go) only ever remove by uuid, so this delegation is
// sufficient for them; the actual environment-scoping bug is covered by the
// tests/e2e RED tests instead, against a real Docker daemon.
func (f *fakeContainerRuntime) Remove(ctx context.Context, identifier string) error {
	err := f.docker.Remove(ctx, identifier)
	if err != nil {
		return rerrors.Wrap(err, "error removing container")
	}

	return nil
}

// Rename is a no-op stub returning renameErr - renameContainerJob's tests
// (TestRenameContainerJob_Do_ResolvesRuntimeAndRenamesViaRuntime and
// friends) now exercise Rename against a real Docker daemon
// (tests/test_helper), not this fake; it only needs to keep
// fakeContainerRuntime satisfying container_runtime.ContainerRuntime for the
// package's other, still-fake-backed tests.
func (f *fakeContainerRuntime) Rename(_ context.Context, _, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.renameErr
}

// IsContainerRunning is not exercised by any job test today - see Rename's
// comment above.
func (f *fakeContainerRuntime) IsContainerRunning(_ context.Context, _ string) (bool, bool, error) {
	return false, false, nil
}

// Inspect delegates straight to the backing node_clients.Docker's
// ContainerInspect, deliberately NOT reimplementing
// labelBasedRuntime.Inspect's suffix/ownership resolution - same rationale as
// Remove above: the actual environment-scoping behavior is covered by
// container_runtime's own real-Docker unit tests and tests/e2e, not this
// fake.
func (f *fakeContainerRuntime) Inspect(
	ctx context.Context, identifier string,
) (container.InspectResponse, bool, error) {
	api := f.docker.Client()
	if api == nil {
		return container.InspectResponse{}, false, nil
	}

	info, err := api.ContainerInspect(ctx, identifier)
	if err != nil {
		//nolint:nilerr // mirrors labelBasedRuntime.Inspect's contract: not-found is found=false, err=nil
		return container.InspectResponse{}, false, nil
	}

	return info, true, nil
}

// Stop is not exercised by any job test today - see Rename's comment above.
func (f *fakeContainerRuntime) Start(_ context.Context, _ string) error {
	return nil
}

// Stop is not exercised by any job test today - see Rename's comment above.
func (f *fakeContainerRuntime) Stop(_ context.Context, _ string) error {
	return nil
}

// Restart is not exercised by any job test today - see Rename's comment above.
func (f *fakeContainerRuntime) Signal(context.Context, string, string) error {
	panic("unexpected container signal")
}

func (f *fakeContainerRuntime) Restart(_ context.Context, _ string) error {
	return nil
}

// Stats is not exercised by any job test today - see Rename's comment above.
func (f *fakeContainerRuntime) Stats(_ context.Context, _ string) (domain.ContainerStats, error) {
	return domain.ContainerStats{}, nil
}

// Exec delegates straight to the backing node_clients.Docker's Exec,
// deliberately NOT reimplementing labelBasedRuntime.Exec's suffix/ownership
// resolution - same rationale as Remove/Inspect above: copy_to_volume.go's
// copyFileJob (this fake's actual consumer, unlike Rename/Stop/Restart/Stats)
// always resolves the unscoped/default environment for a loader container
// that was itself created unscoped, so there's no suffix mismatch for this
// fake to get right; the real environment-scoping behavior is covered by
// container_runtime's own real-Docker unit tests and tests/e2e.
func (f *fakeContainerRuntime) Exec(
	ctx context.Context, identifier string, cfg container.ExecOptions,
) ([]byte, int, error) {
	out, err := f.docker.Exec(ctx, identifier, cfg)
	if err != nil {
		return nil, 0, rerrors.Wrap(err, "error executing in container")
	}

	return out, 0, nil
}

func (f *fakeContainerRuntime) CopyFromContainer(context.Context, string, string) ([]byte, error) {
	return nil, nil
}

func (f *fakeContainerRuntime) CopyToContainer(context.Context, string, string, []byte, fs.FileMode) error {
	return nil
}

// CreateNetwork returns createNetworkErr (nil by default) so
// TestUpgradeSmerdHandler_FailurePath_NetworkCreateFails can inject a
// prepare_verv_config failure without a real Docker daemon.
// ConnectToNetwork/DisconnectFromNetworks are no-op stubs, not exercised by
// any job test today - see Rename's comment above.
// createContainerJob/pauseOldContainerJob/prepareUpgradeVervConfigJob's real
// network-suffixing behavior is covered by container_runtime's own
// real-Docker unit tests and tests/e2e, not this fake.
func (f *fakeContainerRuntime) CreateNetwork(_ context.Context, _ string) error {
	return f.createNetworkErr
}

func (f *fakeContainerRuntime) ConnectToNetwork(_ context.Context, _ container_runtime.ConnectToNetworkRequest) error {
	return nil
}

func (f *fakeContainerRuntime) DisconnectFromNetworks(_ context.Context, _ string, _ []string) error {
	return nil
}

// PullImage delegates straight to the backing node_clients.Docker's PullImage -
// same rationale as Exec above: node-wide, no suffix/ownership resolution to
// get right in the first place.
func (f *fakeContainerRuntime) PullImage(ctx context.Context, imageName string) (image.InspectResponse, error) {
	img, err := f.docker.PullImage(ctx, imageName)
	if err != nil {
		return image.InspectResponse{}, rerrors.Wrap(err, "error pulling image")
	}

	return img, nil
}

// ListOccupiedPorts delegates straight to the backing node_clients.Docker's
// ListOccupiedPorts - same rationale as PullImage above, and lets tests keep
// injecting occupancy via fakeDocker.listOccupiedPortsResp.
func (f *fakeContainerRuntime) ListOccupiedPorts(ctx context.Context) ([]uint32, error) {
	ports, err := f.docker.ListOccupiedPorts(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing occupied ports")
	}

	return ports, nil
}

func (f *fakeContainerRuntime) ListAllContainers(context.Context, uint32) ([]container.Summary, error) {
	return nil, nil
}

// ContainerAddress uses the real addressing a bare binary on a local daemon gets.
func (f *fakeContainerRuntime) ContainerAddress(info container.InspectResponse, containerPort int) (string, error) {
	addressing := container_runtime.NewAddressing("unix:///var/run/docker.sock")

	address, err := addressing.Address(info, containerPort)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	return address, nil
}

func (f *fakeContainerRuntime) Logs(context.Context, string, container_runtime.LogsRequest) (io.ReadCloser, error) {
	return nil, nil
}

func (f *fakeContainerRuntime) InspectAny(context.Context, string) (container.InspectResponse, bool, error) {
	return container.InspectResponse{}, false, nil
}

func (f *fakeContainerRuntime) EnsureVolume(context.Context, container_runtime.EnsureVolumeRequest) error {
	return nil
}

func (f *fakeContainerRuntime) RemoveVolume(context.Context, string) error {
	return nil
}

func (f *fakeContainerRuntime) ListNetworks(context.Context, bool) ([]container_runtime.NetworkInfo, error) {
	return nil, nil
}

func (f *fakeContainerRuntime) InspectNetwork(context.Context, string) (container_runtime.NetworkInfo, error) {
	return container_runtime.NetworkInfo{}, nil
}

func (f *fakeContainerRuntime) CreateManagedNetwork(
	context.Context, container_runtime.CreateNetworkRequest,
) (container_runtime.NetworkInfo, error) {
	return container_runtime.NetworkInfo{}, nil
}

func (f *fakeContainerRuntime) RemoveNetwork(context.Context, string) error {
	return nil
}

func (f *fakeContainerRuntime) AttachContainer(context.Context, container_runtime.AttachContainerRequest) error {
	return nil
}

func (f *fakeContainerRuntime) DetachContainer(context.Context, string, string) error {
	return nil
}

// fakeNodeClients is a minimal node_clients.NodeClients wrapping a
// fakeDocker, for jobs (like createScratchContainerJob) that depend on the
// full NodeClients container but only ever call Docker() on it.
type fakeNodeClients struct {
	docker      *fakeDocker
	localState  node_clients.StateManager
	portManager node_clients.PortManager
}

func newFakeNodeClients(docker *fakeDocker) *fakeNodeClients {
	return &fakeNodeClients{docker: docker, localState: newFakeStateManager(local_state.State{})}
}

func (f *fakeNodeClients) Docker() node_clients.Docker {
	return f.docker
}

func (f *fakeNodeClients) PortManager() node_clients.PortManager {
	return f.portManager
}

func (f *fakeNodeClients) PortManagerContainer() *ports.Container {
	return nil
}

func (f *fakeNodeClients) LocalStateManager() node_clients.StateManager {
	return f.localState
}

func (f *fakeNodeClients) HardwareManager() node_clients.HardwareManager {
	return nil
}

func (f *fakeNodeClients) TransferIO() transfer_io.TransferIO {
	return nil
}

// withPortManager attaches a real ports.PortManager (in-memory, no external
// dependency beyond a local net.Listen availability probe) so jobs like
// upgrade_smerd.go's pauseOldContainerJob/prepareUpgradeVervConfigJob can be
// exercised at unit level without a hand-written PortManager fake.
func (f *fakeNodeClients) withPortManager(pm node_clients.PortManager) *fakeNodeClients {
	f.portManager = pm

	return f
}

// fakeStateManager is a minimal in-memory implementation of
// node_clients.StateManager for exercising enable_statefull's jobs without
// touching disk - the real local_state.Manager persists to a JSON file on
// every Set/SetAndRelease call.
type fakeStateManager struct {
	mu    sync.Mutex
	state local_state.State
}

func newFakeStateManager(initial local_state.State) *fakeStateManager {
	return &fakeStateManager{state: initial}
}

func (f *fakeStateManager) Start() error { return nil }
func (f *fakeStateManager) Stop() error  { return nil }

func (f *fakeStateManager) Set(st local_state.State) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.state = st
}

func (f *fakeStateManager) Get() local_state.State {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.state
}

// GetForUpdate/SetAndRelease mirror local_state.Manager's lock/unlock
// contract: GetForUpdate acquires the lock and SetAndRelease releases it.
func (f *fakeStateManager) GetForUpdate() local_state.State {
	f.mu.Lock()

	return f.state
}

func (f *fakeStateManager) SetAndRelease(st local_state.State) {
	_ = f.SaveAndRelease(st)
}

func (f *fakeStateManager) SaveAndRelease(st local_state.State) error {
	f.state = st
	f.mu.Unlock()

	return nil
}

func (f *fakeStateManager) ValidateVelezPrivateKey(_ string) bool { return false }

// fakeClusterStorage is a minimal in-memory implementation of
// storage.Storage (== cluster_clients.ClusterStateManager) for exercising
// enable_statefull's update_cluster_state/init_node_storage/register_plugin
// jobs without a real Postgres-backed cluster state. Nodes/services/
// deployments/plugins are the only configurable accessors; the rest return
// nil since no job under test calls them.
type fakeClusterStorage struct {
	nodes             storage.NodesStorage
	services          storage.ServicesStorage
	deployments       storage.DeploymentsStorage
	plugins           storage.PluginsStorage
	environments      storage.EnvironmentsStorage
	registries        storage.RegistriesStorage
	registryInstances storage.RegistryInstancesStorage
}

func (f *fakeClusterStorage) IsStatefull() bool                                       { return true }
func (f *fakeClusterStorage) Nodes() storage.NodesStorage                             { return f.nodes }
func (f *fakeClusterStorage) Services() storage.ServicesStorage                       { return f.services }
func (f *fakeClusterStorage) Vervonomicons() storage.VervonomiconStorage              { return nil }
func (f *fakeClusterStorage) Deployments() storage.DeploymentsStorage                 { return f.deployments }
func (f *fakeClusterStorage) Plugins() storage.PluginsStorage                         { return f.plugins }
func (f *fakeClusterStorage) ServiceDependencies() storage.ServiceDependenciesStorage { return nil }
func (f *fakeClusterStorage) ServiceResources() storage.ServiceResourcesStorage       { return nil }
func (f *fakeClusterStorage) Tasks() storage.TasksStorage                             { return nil }
func (f *fakeClusterStorage) Jobs() storage.JobsStorage                               { return nil }
func (f *fakeClusterStorage) TxManager() storage.Transactor                           { return nil }

func (f *fakeClusterStorage) Environments() storage.EnvironmentsStorage   { return f.environments }
func (f *fakeClusterStorage) Registries() storage.RegistriesStorage       { return f.registries }
func (f *fakeClusterStorage) ResourceBoxes() storage.ResourceBoxesStorage { return nil }
func (f *fakeClusterStorage) Secrets() storage.SecretsStorage             { return nil }
func (f *fakeClusterStorage) PgInstances() storage.PgInstancesStorage     { return nil }
func (f *fakeClusterStorage) Runners() storage.RunnersStorage             { return nil }
func (f *fakeClusterStorage) RegistryInstances() storage.RegistryInstancesStorage {
	return f.registryInstances
}

func (f *fakeClusterStorage) Settings() storage.SettingsStorage           { return nil }
func (f *fakeClusterStorage) DindInstances() storage.DindInstancesStorage { return nil }
func (f *fakeClusterStorage) Transfers() storage.TransfersStorage         { return nil }
func (f *fakeClusterStorage) Whitelist() storage.WhitelistStorage         { return nil }

// fakeDeploymentsStorage is a minimal in-memory implementation of
// storage.DeploymentsStorage for exercising registerPluginJob's
// CreateSpecification/CreateDeployment calls without a database. Only the
// methods registerPluginJob actually calls are configurable; the rest panic
// if hit since the job under test never invokes them.
type fakeDeploymentsStorage struct {
	mu sync.Mutex

	createSpecificationCalledWith []deployments_queries.CreateSpecificationParams
	createSpecificationResp       int64
	createSpecificationErr        error

	createDeploymentCalledWith []deployments_queries.CreateDeploymentParams
	createDeploymentErr        error
}

func newFakeDeploymentsStorage() *fakeDeploymentsStorage {
	return &fakeDeploymentsStorage{}
}

func (f *fakeDeploymentsStorage) CreateSpecification(
	_ context.Context, arg deployments_queries.CreateSpecificationParams,
) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.createSpecificationCalledWith = append(f.createSpecificationCalledWith, arg)

	return f.createSpecificationResp, f.createSpecificationErr
}

func (f *fakeDeploymentsStorage) CreateDeployment(
	_ context.Context, arg deployments_queries.CreateDeploymentParams,
) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.createDeploymentCalledWith = append(f.createDeploymentCalledWith, arg)

	return 0, f.createDeploymentErr
}

func (f *fakeDeploymentsStorage) GetSpecificationById(
	_ context.Context, _ int64,
) (deployments_queries.GetSpecificationByIdRow, error) {
	return deployments_queries.GetSpecificationByIdRow{}, nil
}

func (f *fakeDeploymentsStorage) UpdateDeploymentStatus(
	_ context.Context, _ deployments_queries.UpdateDeploymentStatusParams,
) error {
	return nil
}

func (f *fakeDeploymentsStorage) List(
	_ context.Context, _ domain.ListDeploymentsReq,
) ([]domain.Deployment, error) {
	return nil, nil
}

func (f *fakeDeploymentsStorage) ListDeployments(
	_ context.Context, _ domain.ListDeploymentsReq,
) (domain.DeploymentList, error) {
	return domain.DeploymentList{}, nil
}

func (f *fakeDeploymentsStorage) WithTx(_ *sql.Tx) deployments_queries.Querier {
	return f
}

// fakePluginsStorage is a minimal in-memory implementation of
// storage.PluginsStorage for exercising registerPluginJob's UpsertPlugin
// call without a database.
type fakePluginsStorage struct {
	mu sync.Mutex

	upsertPluginCalledWith []plugins_queries.UpsertPluginParams
	upsertPluginErr        error
}

func newFakePluginsStorage() *fakePluginsStorage {
	return &fakePluginsStorage{}
}

func (f *fakePluginsStorage) ListPlugins(_ context.Context) ([]domain.PluginBaseInfo, error) {
	return nil, nil
}

func (f *fakePluginsStorage) UpsertPlugin(_ context.Context, arg plugins_queries.UpsertPluginParams) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.upsertPluginCalledWith = append(f.upsertPluginCalledWith, arg)

	return f.upsertPluginErr
}

// fakeNodesStorage is a minimal in-memory implementation of
// storage.NodesStorage for exercising init_node_storage's InitNode call.
type fakeNodesStorage struct {
	mu            sync.Mutex
	initNodeErr   error
	initNodeCalls int
	lastRegion    string
}

func (f *fakeNodesStorage) InitNode(_ context.Context, region string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.initNodeCalls++

	f.lastRegion = region

	return f.initNodeErr
}

func (f *fakeNodesStorage) UpdateOnline(_ context.Context, _, _ float64, _, _ uint64) error {
	return nil
}

func (f *fakeNodesStorage) List(_ context.Context, _ domain.ListNodesReq) (domain.NodesList, error) {
	return domain.NodesList{}, nil
}

// fakeContainerAPI is a minimal hand-written fake for the narrow docker
// client.APIClient slices copy_to_volume's startLoaderContainerJob (startAPI)
// and copyFileJob (copyAPI) depend on - container start/stop and tar-based
// copy - so those jobs are unit-testable without implementing the full
// (100+ method) client.APIClient interface and without minimock.
type fakeContainerAPI struct {
	// client.APIClient is embedded as a nil interface value purely so
	// fakeContainerAPI satisfies the full (100+ method) interface and can be
	// injected via fakeDocker.withClient - only the methods explicitly
	// defined below are actually safe to call; anything else panics on the
	// nil embedded value, same as calling a method on a nil interface.
	client.APIClient

	mu sync.Mutex

	startErr        error
	startCalledWith []string

	stopErr        error
	stopCalledWith []string

	copyErr error
	// copyErrOnCall, if non-zero, makes CopyToContainer return copyErr only
	// on its Nth call (1-indexed) and succeed on every other call - used to
	// simulate one file failing mid-loop while earlier files already
	// succeeded.
	copyErrOnCall  int
	copyCalledWith []fakeCopyCall

	inspectResp container.InspectResponse
	inspectErr  error

	volumeInspectResp volume.Volume
	volumeInspectErr  error

	pauseErr        error
	pauseCalledWith []string

	unpauseErr        error
	unpauseCalledWith []string

	copyFromResp []byte
	copyFromErr  error
}

type fakeCopyCall struct {
	containerID string
	dstPath     string
}

func newFakeContainerAPI() *fakeContainerAPI {
	return &fakeContainerAPI{}
}

func (f *fakeContainerAPI) ContainerStart(_ context.Context, containerID string, _ container.StartOptions) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.startCalledWith = append(f.startCalledWith, containerID)

	return f.startErr
}

func (f *fakeContainerAPI) ContainerStop(_ context.Context, containerID string, _ container.StopOptions) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.stopCalledWith = append(f.stopCalledWith, containerID)

	return f.stopErr
}

func (f *fakeContainerAPI) ContainerInspect(_ context.Context, _ string) (container.InspectResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.inspectResp, f.inspectErr
}

func (f *fakeContainerAPI) VolumeInspect(_ context.Context, _ string) (volume.Volume, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.volumeInspectResp, f.volumeInspectErr
}

func (f *fakeContainerAPI) CopyToContainer(
	_ context.Context,
	containerID string,
	dstPath string,
	content io.Reader,
	_ container.CopyToContainerOptions,
) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	_, err := io.ReadAll(content)
	if err != nil {
		return rerrors.Wrap(err, "error reading fake copy content")
	}

	call := fakeCopyCall{
		containerID: containerID,
		dstPath:     dstPath,
	}

	f.copyCalledWith = append(f.copyCalledWith, call)

	if f.copyErrOnCall != 0 {
		if len(f.copyCalledWith) == f.copyErrOnCall {
			return f.copyErr
		}

		return nil
	}

	return f.copyErr
}

func (f *fakeContainerAPI) ContainerPause(_ context.Context, containerID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.pauseCalledWith = append(f.pauseCalledWith, containerID)

	return f.pauseErr
}

func (f *fakeContainerAPI) ContainerUnpause(_ context.Context, containerID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.unpauseCalledWith = append(f.unpauseCalledWith, containerID)

	return f.unpauseErr
}

// CopyFromContainer returns copyFromResp wrapped as a single-entry tar
// stream, mirroring what the real Docker engine returns for a file path -
// getConfigFromScratchContainerJob's readFileFromContainer unwraps that tar
// layer itself, same as dockerutils.ReadFromContainer does.
func (f *fakeContainerAPI) CopyFromContainer(
	_ context.Context, _ string, _ string,
) (io.ReadCloser, container.PathStat, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.copyFromErr != nil {
		return nil, container.PathStat{}, f.copyFromErr
	}

	var buf bytes.Buffer

	tw := tar.NewWriter(&buf)

	_ = tw.WriteHeader(&tar.Header{Name: "content", Size: int64(len(f.copyFromResp))})
	_, _ = tw.Write(f.copyFromResp)
	_ = tw.Close()

	return io.NopCloser(&buf), container.PathStat{}, nil
}

// fakeVpnClient is a minimal in-memory implementation of
// cluster_clients.VervClosedNetworkClient for exercising
// connect_service_to_vpn's namespace/client-key jobs without a real
// Headscale server. Only the methods those jobs actually call are
// configurable; the rest return zero values since the jobs under test never
// invoke them.
type fakeVpnClient struct {
	mu sync.Mutex

	namespaces map[string]domain.VcnNamespace

	getNamespaceErr    error
	createNamespaceErr error

	authKeyResp domain.VcnAuthKey
	authKeyErr  error

	issuedKey   string
	issueKeyErr error
	issueCalls  int
}

func newFakeVpnClient() *fakeVpnClient {
	return &fakeVpnClient{namespaces: make(map[string]domain.VcnNamespace)}
}

func (f *fakeVpnClient) CreateNamespace(_ context.Context, name string) (domain.VcnNamespace, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.createNamespaceErr != nil {
		return domain.VcnNamespace{}, f.createNamespaceErr
	}

	ns := domain.VcnNamespace{Id: "ns-" + name, Name: name}

	f.namespaces[name] = ns

	return ns, nil
}

func (f *fakeVpnClient) GetNamespace(_ context.Context, name string) (domain.VcnNamespace, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.getNamespaceErr != nil {
		return domain.VcnNamespace{}, f.getNamespaceErr
	}

	return f.namespaces[name], nil
}

func (f *fakeVpnClient) ListNamespaces(_ context.Context) ([]domain.VcnNamespace, error) {
	return nil, nil
}

func (f *fakeVpnClient) ListNodes(_ context.Context) ([]domain.VcnNode, error) {
	return nil, nil
}

func (f *fakeVpnClient) DeleteNamespace(_ context.Context, _ string) error {
	return nil
}

func (f *fakeVpnClient) GetClientAuthKey(_ context.Context, _ domain.GetVcnAuthKeyReq) (domain.VcnAuthKey, error) {
	return f.authKeyResp, f.authKeyErr
}

func (f *fakeVpnClient) IssueClientKey(_ context.Context, _ domain.IssueClientKey) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.issueCalls++

	return f.issuedKey, f.issueKeyErr
}

func (f *fakeVpnClient) RegisterNode(_ context.Context, _ domain.RegisterVcnNodeReq) error {
	return nil
}

// fakeServiceDiscovery is a minimal in-memory implementation of
// cluster_clients.ServiceDiscovery (== makosh_be.MakoshBeAPIClient) for
// exercising connect_service_to_vpn's add_makosh_record job without a real
// makosh server.
type fakeServiceDiscovery struct {
	mu sync.Mutex

	upsertErr        error
	upsertCalledWith []*makosh_be.UpsertEndpoints_Request
}

func newFakeServiceDiscovery() *fakeServiceDiscovery {
	return &fakeServiceDiscovery{}
}

func (f *fakeServiceDiscovery) Version(
	_ context.Context, _ *makosh_be.Version_Request, _ ...grpc.CallOption,
) (*makosh_be.Version_Response, error) {
	return &makosh_be.Version_Response{}, nil
}

func (f *fakeServiceDiscovery) ListEndpoints(
	_ context.Context, _ *makosh_be.ListEndpoints_Request, _ ...grpc.CallOption,
) (*makosh_be.ListEndpoints_Response, error) {
	return &makosh_be.ListEndpoints_Response{}, nil
}

func (f *fakeServiceDiscovery) DeleteEndpoints(
	_ context.Context, _ *makosh_be.DeleteEndpoints_Request, _ ...grpc.CallOption,
) (*makosh_be.DeleteEndpoints_Response, error) {
	return &makosh_be.DeleteEndpoints_Response{}, nil
}

func (f *fakeServiceDiscovery) UpsertEndpoints(
	_ context.Context, in *makosh_be.UpsertEndpoints_Request, _ ...grpc.CallOption,
) (*makosh_be.UpsertEndpoints_Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.upsertCalledWith = append(f.upsertCalledWith, in)

	if f.upsertErr != nil {
		return nil, f.upsertErr
	}

	return &makosh_be.UpsertEndpoints_Response{}, nil
}

// fakeContainerService is a minimal in-memory implementation of
// service.ContainerService for exercising upgrade_smerd's
// checkSelfUpgradeJob/captureOldContainerJob without a real Docker-backed
// service layer. Only InspectSmerd is configurable; the rest return zero
// values since the jobs under test never invoke them.
type fakeContainerService struct {
	mu sync.Mutex

	inspectResp *velez_api.Smerd
	inspectErr  error

	// inspectFailFor, if non-empty, makes InspectSmerd return inspectErr only
	// when called with this exact contID - any other contID succeeds with
	// inspectResp instead. Lets tests exercise resolveCurrentContainer's
	// fallback path (a bare-name call fails, a resolved-id call succeeds)
	// without inspectErr unconditionally failing every call.
	inspectFailFor string

	inspectCalledWith []string
}

func newFakeContainerService() *fakeContainerService {
	return &fakeContainerService{}
}

func (f *fakeContainerService) ListSmerds(
	_ context.Context, _ *velez_api.ListSmerds_Request,
) (*velez_api.ListSmerds_Response, error) {
	return &velez_api.ListSmerds_Response{}, nil
}

func (f *fakeContainerService) DropSmerds(
	_ context.Context, _ *velez_api.DropSmerd_Request,
) (*velez_api.DropSmerd_Response, error) {
	return &velez_api.DropSmerd_Response{}, nil
}

func (f *fakeContainerService) StartContainer(_ context.Context, _, _ string) error {
	return nil
}

func (f *fakeContainerService) StopContainer(_ context.Context, _, _ string) error {
	return nil
}

func (f *fakeContainerService) RestartContainer(_ context.Context, _, _ string) error {
	return nil
}

func (f *fakeContainerService) ListContainers(
	_ context.Context, _ *velez_api.ListContainers_Request,
) (*velez_api.ListContainers_Response, error) {
	return &velez_api.ListContainers_Response{}, nil
}

func (f *fakeContainerService) ListLiveContainers(
	ctx context.Context, req *velez_api.ListContainers_Request,
) (*velez_api.ListContainers_Response, error) {
	return f.ListContainers(ctx, req)
}

func (f *fakeContainerService) GetContainer(
	_ context.Context, _ *velez_api.GetContainer_Request,
) (*velez_api.DockerContainer, error) {
	return nil, nil
}

func (f *fakeContainerService) WatchContainerLogs(
	_ context.Context,
	_ *velez_api.WatchContainerLogs_Request,
	_ func(*velez_api.WatchContainerLogs_Response) error,
) error {
	return nil
}

func (f *fakeContainerService) FinishOnboarding(
	_ context.Context, _ *velez_api.FinishOnboarding_Request,
) (*velez_api.FinishOnboarding_Response, error) {
	return &velez_api.FinishOnboarding_Response{}, nil
}

func (f *fakeContainerService) PreviewRegisterContainer(
	_ context.Context, _ *velez_api.PreviewRegisterContainer_Request,
) (*velez_api.PreviewRegisterContainer_Response, error) {
	return &velez_api.PreviewRegisterContainer_Response{}, nil
}

func (f *fakeContainerService) InspectSmerd(_ context.Context, _, contID string) (*velez_api.Smerd, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.inspectCalledWith = append(f.inspectCalledWith, contID)

	if f.inspectFailFor == "" || contID == f.inspectFailFor {
		return f.inspectResp, f.inspectErr
	}

	return f.inspectResp, nil
}

func (f *fakeContainerService) ConnectToNetwork(_ context.Context, _ domain.Connection) error {
	return nil
}

func (f *fakeContainerService) DisconnectFromNetwork(_ context.Context, _ domain.Connection) error {
	return nil
}

func (f *fakeContainerService) SelfRedeploy(_ context.Context, _, _ string) error {
	return nil
}

// fakeConfigurationService is a minimal in-memory implementation of
// service.ConfigurationService for exercising upgrade_smerd's
// fetchUpgradeConfigJob without a real Matreshka instance. Only
// GetEnvFromApi is configurable; the rest return zero values since the jobs
// under test never invoke them.
type fakeConfigurationService struct {
	mu sync.Mutex

	envResp *evon.Node
	envErr  error

	envCalledWith []domain.ConfigMeta
}

func newFakeConfigurationService() *fakeConfigurationService {
	return &fakeConfigurationService{}
}

func (f *fakeConfigurationService) GetVervFromApi(_ context.Context, _ domain.ConfigMeta) (matreshka.AppConfig, error) {
	return matreshka.AppConfig{}, nil
}

func (f *fakeConfigurationService) GetEnvFromApi(_ context.Context, meta domain.ConfigMeta) (*evon.Node, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.envCalledWith = append(f.envCalledWith, meta)

	if f.envResp == nil && f.envErr == nil {
		// Matches configurator.ConfigurationServiceImpl.GetEnvFromApi's real contract:
		// an empty (not-found) config still comes back as a non-nil zero
		// Node, never a bare nil - evon.NodeStorage.AddNode panics on nil.
		return &evon.Node{}, nil
	}

	return f.envResp, f.envErr
}

func (f *fakeConfigurationService) UpdateConfig(_ context.Context, _ domain.AppConfig) error {
	return nil
}

func (f *fakeConfigurationService) GetPlainFromApi(_ context.Context, _ domain.ConfigMeta) ([]byte, error) {
	return nil, nil
}

func (f *fakeConfigurationService) SubscribeOnChanges(_ ...string) error {
	return nil
}

func (f *fakeConfigurationService) UnsubscribeFromChanges(_ ...string) error {
	return nil
}

func (f *fakeConfigurationService) GetUpdates() <-chan domain.ConfigurationPatch {
	return nil
}

// fakeAddressBook is a service.AddressBook that records Sync calls and returns
// syncErr from them; every other method is a no-op.
type fakeAddressBook struct {
	mu sync.Mutex

	syncErr        error
	syncCalledWith []string
}

func newFakeAddressBook() *fakeAddressBook {
	return &fakeAddressBook{}
}

func (f *fakeAddressBook) Addresses(_ context.Context, _, _ string) ([]domain.ServiceAddress, error) {
	return nil, nil
}

func (f *fakeAddressBook) Rebuild(_ context.Context) error {
	return nil
}

func (f *fakeAddressBook) RebuildAsync(_ context.Context) error {
	return nil
}

func (f *fakeAddressBook) RebuildStatus() domain.AddressRebuildStatus {
	return domain.AddressRebuildStatus{}
}

func (f *fakeAddressBook) Sync(_ context.Context, serviceName string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.syncCalledWith = append(f.syncCalledWith, serviceName)

	return f.syncErr
}

func (f *fakeAddressBook) Drop(_ context.Context, _ string) error {
	return nil
}

func (f *fakeClusterStorage) Containers() storage.ContainersStorage       { return nil }
func (f *fakeNodesStorage) GetOwnNodeId(_ context.Context) (int32, error) { return 1, nil }
