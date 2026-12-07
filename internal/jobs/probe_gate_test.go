package jobs

import (
	"go.redsock.ru/rerrors"

	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	protobuf "google.golang.org/protobuf/proto"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain/probes"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/tasks_queries"
)

func TestResolveReadinessProbe(t *testing.T) {
	t.Parallel()

	probe := &velez_api.Probe{
		Type:           velez_api.Probe_TCP,
		Target:         &velez_api.Probe_TcpTarget_{TcpTarget: &velez_api.Probe_TcpTarget{Port: 80}},
		IntervalSecond: 1,
	}
	override := &velez_api.Probe{
		Type:           velez_api.Probe_TCP,
		Target:         &velez_api.Probe_TcpTarget_{TcpTarget: &velez_api.Probe_TcpTarget{Port: 81}},
		IntervalSecond: 1,
	}
	labels := map[string]string{}
	require.NoError(t, probes.Pack(labels, nil, probe))

	got, err := resolveReadinessProbe(nil, labels)
	require.NoError(t, err)
	require.True(t, protobuf.Equal(probe, got))

	got, err = resolveReadinessProbe(override, labels)
	require.NoError(t, err)
	require.Same(t, override, got)

	got, err = resolveReadinessProbe(nil, nil)
	require.NoError(t, err)
	require.Nil(t, got)

	labels[probes.ReadinessLabel] = "invalid"
	_, err = resolveReadinessProbe(nil, labels)
	require.Error(t, err)
}

func TestProbeGateFailurePreservesReplacement(t *testing.T) {
	t.Parallel()

	preserved := false
	job := &probeGateJob{preserveReplacement: &preserved}
	job.OnFailure()
	require.True(t, preserved)
}

type failureAwareTestJob struct {
	orderedJob

	isNotified bool
}

func (j *failureAwareTestJob) OnFailure() {
	j.isNotified = true
}

var errFailureAwareTest = rerrors.New("test failure")

func TestFailureNotificationOnlyForFailedCheckpoint(t *testing.T) {
	t.Parallel()

	for _, isResumed := range []bool{false, true} {
		t.Run(strconv.FormatBool(isResumed), func(t *testing.T) {
			t.Parallel()

			tasks := newFakeTasksStorage()
			checkpoints := newFakeJobsStorage()
			create := tasks_queries.CreateTaskParams{EntityID: "test", Action: testAction}
			task, err := tasks.CreateTask(t.Context(), create)
			require.NoError(t, err)

			calls := []string{}
			first := &failureAwareTestJob{orderedJob: orderedJob{name: "first", log: &calls, failure: errFailureAwareTest}}
			second := &orderedJob{name: "second", log: &calls, failure: errFailureAwareTest}

			if isResumed {
				checkpoints.seedDone(task.ID, "first")
			}

			worker := NewTaskWorker(tasks, checkpoints, NewRegistry(), "test-worker", time.Hour, 1)
			named := []NamedJob{{Name: "first", Job: first}, {Name: "second", Job: second}}

			err = worker.runJobs(t.Context(), task.ID, &dummyContext{}, named)
			require.Error(t, err)
			require.Equal(t, !isResumed, first.isNotified)
		})
	}
}
