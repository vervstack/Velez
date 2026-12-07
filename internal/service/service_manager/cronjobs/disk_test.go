package cronjobs

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/timestamppb"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
)

func TestDiskStorePersistsAndRetainsRuns(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "local_state.json")
	store := NewDiskStore(path)
	job := &velez_api.CronJob{
		Name: testCronName, ServiceName: testServiceName, Environment: "prod", Schedule: everyMinuteSchedule,
	}
	err := store.Upsert(job)
	require.NoError(t, err)

	for i := range 21 {
		run := &velez_api.CronRun{Status: "running", StartedAt: timestamppb.New(time.Unix(int64(i), 0))}

		err = store.RecordRun(testServiceName, "prod", testCronName, run)
		require.NoError(t, err)
	}

	store = NewDiskStore(path)

	stored, runs, err := store.Get(testServiceName, "prod", testCronName)
	require.NoError(t, err)
	require.Len(t, runs, 20)
	require.Equal(t, int64(1), runs[0].GetStartedAt().GetSeconds())
	require.Equal(t, int64(20), stored.GetLastRun().GetStartedAt().GetSeconds())

	finished := &velez_api.CronRun{Status: "ok", StartedAt: timestamppb.New(time.Unix(20, 0))}

	err = store.RecordRun(testServiceName, "prod", testCronName, finished)
	require.NoError(t, err)

	stored, runs, err = store.Get(testServiceName, "prod", testCronName)
	require.NoError(t, err)
	require.Len(t, runs, 20)
	require.Equal(t, "ok", stored.GetLastRun().GetStatus())
}
