package tasks_api_impl

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/sqlc-dev/pqtype"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/metadata"
	goproto "google.golang.org/protobuf/proto"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/jobs_queries"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/tasks_queries"
)

const (
	entityId = "my-smerd"
)

// fakeVervServices is a pure in-process double: only ResolveEnvironmentSuffix
// is exercised (CreateSmerdStream folds its result into the entity id via
// jobs.SmerdEntityID). The embedded interface satisfies the rest of the
// surface and panics if anything else is ever called.
type fakeVervServices struct {
	service.VervServicesService

	suffix string
}

func (f fakeVervServices) ResolveEnvironmentSuffix(_ context.Context, _ string) (string, error) {
	return f.suffix, nil
}

var (
	errTest = errors.New("boom")
)

// fakeJobsEngine is a minimal hand-written fake for jobs.Engine, following
// this repo's convention (see internal/jobs/fakes_test.go) of small
// hand-written fakes over generated mocks for narrow interfaces. Enqueue
// just records what it was called with and returns a canned response; Watch
// replays a preset sequence of tasks_queries.VelezTask values onto a channel,
// mirroring the real engine.Watch's contract of closing the channel once the
// sequence is exhausted (or ctx is cancelled).
type fakeJobsEngine struct {
	enqueueResp tasks_queries.VelezTask
	enqueueErr  error

	enqueueCalls []enqueueCall
	watchCalls   []watchCall

	watchSequence []tasks_queries.VelezTask

	listJobsResp []jobs.JobStatus
	listJobsErr  error
}

type enqueueCall struct {
	entityID string
	action   string
}

type watchCall struct {
	entityID string
	action   string
}

func (f *fakeJobsEngine) Enqueue(_ context.Context, entityID, action string, _ any) (tasks_queries.VelezTask, error) {
	f.enqueueCalls = append(f.enqueueCalls, enqueueCall{entityID: entityID, action: action})

	return f.enqueueResp, f.enqueueErr
}

func (f *fakeJobsEngine) ListJobs(_ context.Context, _ tasks_queries.VelezTask) ([]jobs.JobStatus, error) {
	return f.listJobsResp, f.listJobsErr
}

func (f *fakeJobsEngine) Latest(
	_ context.Context, _, _ string,
) (sql.Null[tasks_queries.VelezTask], error) {
	return sql.Null[tasks_queries.VelezTask]{}, nil
}

func (f *fakeJobsEngine) EnqueueReplacing(_ context.Context, _, _ string, _ any) (tasks_queries.VelezTask, error) {
	return tasks_queries.VelezTask{}, nil
}

func (f *fakeJobsEngine) ListProvisioning(
	_ context.Context, _ []string, _ time.Time,
) ([]jobs.ProvisioningEntry, error) {
	return nil, nil
}

func (f *fakeJobsEngine) DismissFailed(_ context.Context, _, _ string) error {
	return nil
}

func (f *fakeJobsEngine) SetRegistry(_ *jobs.Registry) {}

func (f *fakeJobsEngine) BeginDrain() {}

func (f *fakeJobsEngine) WaitForDrain(_ context.Context) error { return nil }

func (f *fakeJobsEngine) WatchAfter(
	ctx context.Context, entityID, action string, _ int64,
) <-chan tasks_queries.VelezTask {
	return f.Watch(ctx, entityID, action)
}

func (f *fakeJobsEngine) Watch(ctx context.Context, entityID, action string) <-chan tasks_queries.VelezTask {
	f.watchCalls = append(f.watchCalls, watchCall{entityID: entityID, action: action})

	ch := make(chan tasks_queries.VelezTask)

	go func() {
		defer close(ch)

		for _, task := range f.watchSequence {
			select {
			case ch <- task:
			case <-ctx.Done():
				return
			}
		}
	}()

	return ch
}

// fakeTaskStatusStream is a minimal fake grpc.ServerStreamingServer[velez_api.TaskStatus]
// - only Send and Context are exercised by CreateSmerdStream, so the rest of
// the grpc.ServerStream surface is left as no-op stubs.
type fakeTaskStatusStream struct {
	ctx  context.Context
	sent []*velez_api.TaskStatus
}

func (f *fakeTaskStatusStream) Send(status *velez_api.TaskStatus) error {
	f.sent = append(f.sent, status)

	return nil
}

func (f *fakeTaskStatusStream) Context() context.Context { return f.ctx }

func (f *fakeTaskStatusStream) SetHeader(metadata.MD) error  { return nil }
func (f *fakeTaskStatusStream) SendHeader(metadata.MD) error { return nil }
func (f *fakeTaskStatusStream) SetTrailer(metadata.MD)       {}
func (f *fakeTaskStatusStream) SendMsg(any) error            { return nil }
func (f *fakeTaskStatusStream) RecvMsg(any) error            { return nil }

func Test_CreateSmerdStream(t *testing.T) {
	t.Parallel()

	now := time.Now()

	engine := &fakeJobsEngine{
		enqueueResp: tasks_queries.VelezTask{
			ID:       1,
			EntityID: entityId,
			Action:   jobs.CreateSmerdAction,
			Status:   tasks_queries.VelezTaskStatusPENDING,
		},
		watchSequence: []tasks_queries.VelezTask{
			{
				ID:        1,
				EntityID:  entityId,
				Action:    jobs.CreateSmerdAction,
				Status:    tasks_queries.VelezTaskStatusPENDING,
				UpdatedAt: now,
			},
			{
				ID:        1,
				EntityID:  entityId,
				Action:    jobs.CreateSmerdAction,
				Status:    tasks_queries.VelezTaskStatusRUNNING,
				UpdatedAt: now.Add(time.Second),
			},
			{
				ID:        1,
				EntityID:  entityId,
				Action:    jobs.CreateSmerdAction,
				Status:    tasks_queries.VelezTaskStatusDONE,
				UpdatedAt: now.Add(2 * time.Second),
			},
		},
	}

	impl := New(engine, fakeVervServices{}, nil, nil)

	req := &velez_api.CreateSmerd_Request{}

	req.Name = entityId

	stream := &fakeTaskStatusStream{ctx: context.Background()}

	err := impl.CreateSmerdStream(req, stream)
	require.NoError(t, err)

	// Enqueue and Watch must key off the same (entityID, action) pair the
	// unary CreateSmerd uses, so an in-flight unary create and a stream call
	// for the same name attach to the same task instead of double-creating.
	require.Len(t, engine.enqueueCalls, 1)
	require.Equal(t, entityId, engine.enqueueCalls[0].entityID)
	require.Equal(t, jobs.CreateSmerdAction, engine.enqueueCalls[0].action)

	require.Len(t, engine.watchCalls, 1)
	require.Equal(t, entityId, engine.watchCalls[0].entityID)
	require.Equal(t, jobs.CreateSmerdAction, engine.watchCalls[0].action)

	// The stream must have received every status update in order, and closed
	// cleanly (CreateSmerdStream returned nil) once the task reached DONE.
	require.Len(t, stream.sent, 3)
	require.Equal(t, velez_api.TaskStatus_PENDING, stream.sent[0].GetStatus())
	require.Equal(t, velez_api.TaskStatus_RUNNING, stream.sent[1].GetStatus())
	require.Equal(t, velez_api.TaskStatus_DONE, stream.sent[2].GetStatus())
}

func Test_TaskToProto_SetsTaskIdAndJobs(t *testing.T) {
	t.Parallel()

	now := time.Now()

	task := tasks_queries.VelezTask{
		ID:        42,
		EntityID:  entityId,
		Action:    jobs.CreateSmerdAction,
		Status:    tasks_queries.VelezTaskStatusRUNNING,
		UpdatedAt: now,
	}

	jobStatuses := []jobs.JobStatus{
		{Name: "first", Status: jobs_queries.VelezJobStatusDONE},
		{Name: "second", Status: jobs_queries.VelezJobStatusRUNNING},
		{Name: "third", Status: jobs_queries.VelezJobStatusFAILED},
		{Name: "fourth"}, // zero-value status - not started yet
	}

	out := taskToProto(task, jobStatuses)

	require.Equal(t, int64(42), out.GetTaskId())
	require.Equal(t, velez_api.TaskStatus_RUNNING, out.GetStatus())

	require.Len(t, out.GetJobs(), 4)
	require.Equal(t, "first", out.GetJobs()[0].GetName())
	require.Equal(t, velez_api.TaskStatus_DONE, out.GetJobs()[0].GetStatus())
	require.Equal(t, "second", out.GetJobs()[1].GetName())
	require.Equal(t, velez_api.TaskStatus_RUNNING, out.GetJobs()[1].GetStatus())
	require.Equal(t, "third", out.GetJobs()[2].GetName())
	require.Equal(t, velez_api.TaskStatus_FAILED, out.GetJobs()[2].GetStatus())
	require.Equal(t, "fourth", out.GetJobs()[3].GetName())
	require.Equal(t, velez_api.TaskStatus_PENDING, out.GetJobs()[3].GetStatus())
}

func Test_CreateSmerdStream_EnqueueError(t *testing.T) {
	t.Parallel()

	engine := &fakeJobsEngine{
		enqueueErr: errTest,
	}

	impl := New(engine, fakeVervServices{}, nil, nil)

	req := &velez_api.CreateSmerd_Request{}

	req.Name = entityId

	stream := &fakeTaskStatusStream{ctx: context.Background()}

	err := impl.CreateSmerdStream(req, stream)
	require.Error(t, err)
	require.Empty(t, stream.sent)
	// Watch must never be called when Enqueue fails.
	require.Empty(t, engine.watchCalls)
}

type fakeUpgradeWatcher struct {
	snapshots []jobs.ServiceUpgradeSnapshot
}

func (f fakeUpgradeWatcher) Watch(_ context.Context, _ string) <-chan jobs.ServiceUpgradeSnapshot {
	ch := make(chan jobs.ServiceUpgradeSnapshot, len(f.snapshots))

	for _, snapshot := range f.snapshots {
		ch <- snapshot
	}

	close(ch)

	return ch
}

func Test_WatchServiceUpgrade_EmptyServiceName(t *testing.T) {
	t.Parallel()

	impl := New(&fakeJobsEngine{}, fakeVervServices{}, fakeUpgradeWatcher{}, nil)
	stream := &fakeTaskStatusStream{ctx: context.Background()}

	err := impl.WatchServiceUpgrade(&velez_api.WatchServiceUpgrade_Request{}, stream)

	require.ErrorIs(t, err, user_errors.ErrServiceNameRequiredToFind)
	require.Empty(t, stream.sent)
}

func Test_WatchServiceUpgrade_ScheduledIsPendingWithoutJobs(t *testing.T) {
	t.Parallel()

	running := tasks_queries.VelezTask{ID: 7, Status: tasks_queries.VelezTaskStatusRUNNING}
	watcher := fakeUpgradeWatcher{snapshots: []jobs.ServiceUpgradeSnapshot{
		{},
		{
			Task: sql.Null[tasks_queries.VelezTask]{V: running, Valid: true},
			Jobs: []jobs.JobStatus{{Name: "pull", Status: jobs_queries.VelezJobStatusRUNNING}},
		},
	}}

	impl := New(&fakeJobsEngine{}, fakeVervServices{}, watcher, nil)
	stream := &fakeTaskStatusStream{ctx: context.Background()}

	request := &velez_api.WatchServiceUpgrade_Request{ServiceName: "svc"}

	err := impl.WatchServiceUpgrade(request, stream)

	require.NoError(t, err)
	require.Len(t, stream.sent, 2)
	require.Equal(t, velez_api.TaskStatus_PENDING, stream.sent[0].GetStatus())
	require.Empty(t, stream.sent[0].GetJobs())
	require.Equal(t, velez_api.TaskStatus_RUNNING, stream.sent[1].GetStatus())
	require.Equal(t, int64(7), stream.sent[1].GetTaskId())
	require.Len(t, stream.sent[1].GetJobs(), 1)
}

func Test_WatchTask_ReturnsVcnSidecarPublication(t *testing.T) {
	t.Parallel()

	payload := &velez_api.BootstrapVcnSidecarTaskPayload{
		ContainerId: "sidecar", PublishedPort: goproto.Uint32(15432),
	}
	raw, err := json.Marshal(payload)
	require.NoError(t, err)

	engine := &fakeJobsEngine{watchSequence: []tasks_queries.VelezTask{{
		ID: 9, EntityID: "proxy", Action: jobs.BootstrapVcnSidecarAction,
		Status: tasks_queries.VelezTaskStatusDONE, UpdatedAt: time.Now(),
		Context: pqtype.NullRawMessage{RawMessage: raw, Valid: true},
	}}}
	impl := New(engine, fakeVervServices{}, nil, nil)
	stream := &fakeTaskStatusStream{ctx: context.Background()}
	req := &velez_api.WatchTask_Request{EntityId: "proxy", Action: jobs.BootstrapVcnSidecarAction}

	err = impl.WatchTask(req, stream)
	require.NoError(t, err)
	require.Len(t, stream.sent, 1)
	require.Equal(t, "sidecar", stream.sent[0].GetContainerId())
	require.EqualValues(t, 15432, stream.sent[0].GetPublishedPort())
}
