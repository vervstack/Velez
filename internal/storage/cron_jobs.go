package storage

import (
	"context"
	"time"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
)

type CronJobsStorage interface {
	Upsert(job *velez_api.CronJob) error
	List() ([]*velez_api.CronJob, error)
	Get(serviceName, environment, name string) (*velez_api.CronJob, []*velez_api.CronRun, error)
	Delete(serviceName, environment, name string) error
	RecordRun(serviceName, environment, name string, run *velez_api.CronRun) error
	ReserveScheduledRun(ctx context.Context, serviceName, environment, name string, scheduledAt time.Time) (string, error)
	FailStaleCronRuns(ctx context.Context) error
	TrySchedulerLock(ctx context.Context) (release func() error, lost <-chan struct{}, acquired bool, err error)
}
