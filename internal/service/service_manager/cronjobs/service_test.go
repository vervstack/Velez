package cronjobs

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
)

const (
	everyMinuteSchedule = "* * * * *"
	testServiceName     = "service"
	testCronName        = "test"
)

type recordingExecutor struct {
	calls chan string
}

func (e *recordingExecutor) Run(_ context.Context, _ *velez_api.CronJob, _ time.Time) (int32, error) {
	e.calls <- "run"

	return 0, nil
}

func (e *recordingExecutor) ExecHook(_ context.Context, environment string, hook *velez_api.CronHook) error {
	e.calls <- environment + ":" + hook.GetExec().GetContainerName()

	return nil
}

func TestHooksFollowSuccessfulRun(t *testing.T) {
	t.Parallel()

	store := NewDiskStore(filepath.Join(t.TempDir(), "state.json"))
	executor := &recordingExecutor{calls: make(chan string, 3)}
	service := New(func() Store { return store }, executor, func() bool { return false })
	first := &velez_api.CronHook{Exec: &velez_api.CronExec{ContainerName: "first", Command: []string{"true"}}}
	second := &velez_api.CronHook{Exec: &velez_api.CronExec{ContainerName: "second", Command: []string{"true"}}}
	job := &velez_api.CronJob{
		Name: testCronName, ServiceName: testServiceName, Environment: "remote", Image: "alpine",
		Schedule:  everyMinuteSchedule,
		OnSuccess: []*velez_api.CronHook{first, second},
	}
	err := service.Upsert(t.Context(), job)
	require.NoError(t, err)

	req := &velez_api.RunCronJob_Request{ServiceName: testServiceName, Environment: "remote", Name: testCronName}

	_, err = service.RunCronJob(t.Context(), req)
	require.NoError(t, err)

	for _, want := range []string{"run", "remote:first", "remote:second"} {
		select {
		case got := <-executor.calls:
			require.Equal(t, want, got)
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for executor")
		}
	}

	require.Eventually(t, func() bool {
		stored, _, getErr := store.Get(testServiceName, "remote", testCronName)

		return getErr == nil && stored.GetLastRun().GetStatus() == "ok"
	}, time.Second, time.Millisecond)
}
