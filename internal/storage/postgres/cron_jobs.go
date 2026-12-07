package postgres

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"go.redsock.ru/rerrors"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/cron_jobs_queries"
)

type cronJobsStorage struct {
	db      *sql.DB
	queries *cron_jobs_queries.Queries
}

func newCronJobsStorage(db *sql.DB) *cronJobsStorage {
	return &cronJobsStorage{db: db, queries: cron_jobs_queries.New(db)}
}

func (s *cronJobsStorage) Upsert(job *velez_api.CronJob) error {
	copyJob := &velez_api.CronJob{}
	proto.Merge(copyJob, job)

	copyJob.LastRun = nil

	payload, err := json.Marshal(copyJob)
	if err != nil {
		return rerrors.Wrap(err)
	}

	params := cron_jobs_queries.UpsertCronParams{
		ServiceName: job.GetServiceName(),
		Environment: job.GetEnvironment(),
		Name:        job.GetName(),
		Schedule:    job.GetSchedule(),
		IsDisabled:  job.GetIsDisabled(),
		Payload:     payload,
	}

	err = s.queries.UpsertCron(context.Background(), params)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func decodeCron(row cron_jobs_queries.VelezCronJob) (*velez_api.CronJob, error) {
	job := &velez_api.CronJob{}

	err := json.Unmarshal(row.Payload, job)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	job.ServiceName, job.Environment, job.Name = row.ServiceName, row.Environment, row.Name
	job.Schedule, job.IsDisabled = row.Schedule, row.IsDisabled

	return job, nil
}

func (s *cronJobsStorage) List() ([]*velez_api.CronJob, error) {
	rows, err := s.queries.ListCrons(context.Background())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	jobs := make([]*velez_api.CronJob, 0, len(rows))
	for _, row := range rows {
		job, runs, getErr := s.Get(row.ServiceName, row.Environment, row.Name)
		if getErr != nil {
			return nil, rerrors.Wrap(getErr)
		}

		if job == nil {
			continue
		}

		if len(runs) > 0 {
			job.LastRun = runs[len(runs)-1]
		}

		jobs = append(jobs, job)
	}

	return jobs, nil
}

func (s *cronJobsStorage) Get(serviceName, environment, name string) (*velez_api.CronJob, []*velez_api.CronRun, error) {
	ctx := context.Background()
	params := cron_jobs_queries.GetCronParams{ServiceName: serviceName, Environment: environment, Name: name}
	row, err := s.queries.GetCron(ctx, params)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, nil
	}

	if err != nil {
		return nil, nil, rerrors.Wrap(err)
	}

	job, err := decodeCron(row)
	if err != nil {
		return nil, nil, rerrors.Wrap(err)
	}

	runParams := cron_jobs_queries.ListCronRunsParams{ServiceName: serviceName, Environment: environment, Name: name}

	rows, err := s.queries.ListCronRuns(ctx, runParams)
	if err != nil {
		return nil, nil, rerrors.Wrap(err)
	}

	runs := make([]*velez_api.CronRun, 0, len(rows))
	for _, row := range rows {
		run := &velez_api.CronRun{Status: row.Status, StartedAt: timestamppb.New(row.StartedAt), Error: row.Error}
		if row.FinishedAt.Valid {
			run.FinishedAt = timestamppb.New(row.FinishedAt.Time)
		}

		if row.ExitCode.Valid {
			code := row.ExitCode.Int32

			run.ExitCode = &code
		}

		runs = append(runs, run)
	}

	if len(runs) > 0 {
		job.LastRun = runs[len(runs)-1]
	}

	return job, runs, nil
}

func (s *cronJobsStorage) Delete(serviceName, environment, name string) error {
	params := cron_jobs_queries.DeleteCronParams{ServiceName: serviceName, Environment: environment, Name: name}

	err := s.queries.DeleteCron(context.Background(), params)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func (s *cronJobsStorage) RecordRun(serviceName, environment, name string, run *velez_api.CronRun) error {
	params := cron_jobs_queries.UpsertCronRunParams{
		ServiceName: serviceName,
		Environment: environment,
		Name:        name,
		StartedAt:   run.GetStartedAt().AsTime(),
		Status:      run.GetStatus(),
		Error:       run.GetError(),
	}
	if run.GetFinishedAt() != nil {
		params.FinishedAt = sql.NullTime{Time: run.GetFinishedAt().AsTime(), Valid: true}
	}

	if run.ExitCode != nil {
		params.ExitCode = sql.NullInt32{Int32: run.GetExitCode(), Valid: true}
	}

	tx, err := s.db.BeginTx(context.Background(), nil)
	if err != nil {
		return rerrors.Wrap(err)
	}

	defer func() { _ = tx.Rollback() }()

	queries := s.queries.WithTx(tx)

	err = queries.UpsertCronRun(context.Background(), params)
	if err != nil {
		return rerrors.Wrap(err)
	}

	prune := cron_jobs_queries.PruneCronRunsParams{ServiceName: serviceName, Environment: environment, Name: name}

	err = queries.PruneCronRuns(context.Background(), prune)
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = tx.Commit()
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

const (
	cronSchedulerLockId int64 = 0x56454c455a43524f
)

func (s *cronJobsStorage) TrySchedulerLock(ctx context.Context) (func() error, <-chan struct{}, bool, error) {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return nil, nil, false, rerrors.Wrap(err)
	}

	var acquired bool

	err = conn.QueryRowContext(ctx, "SELECT pg_try_advisory_lock($1)", cronSchedulerLockId).Scan(&acquired)
	if err != nil {
		_ = conn.Close()

		return nil, nil, false, rerrors.Wrap(err)
	}

	if !acquired {
		_ = conn.Close()

		return nil, nil, false, nil
	}

	lost := make(chan struct{})
	stop := make(chan struct{})

	var once sync.Once

	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-stop:
				return
			case <-ctx.Done():
				once.Do(func() { close(lost) })

				return
			case <-ticker.C:
				pingCtx, cancel := context.WithTimeout(ctx, time.Second)
				pingErr := conn.PingContext(pingCtx)

				cancel()

				if pingErr != nil {
					once.Do(func() { close(lost) })

					return
				}
			}
		}
	}()

	var releaseOnce sync.Once

	release := func() error {
		var releaseErr error

		releaseOnce.Do(func() {
			close(stop)

			var unlocked bool

			releaseCtx, cancel := context.WithTimeout(context.Background(), time.Second)

			defer cancel()

			releaseErr = conn.QueryRowContext(releaseCtx, "SELECT pg_advisory_unlock($1)", cronSchedulerLockId).Scan(&unlocked)
			if releaseErr != nil || !unlocked {
				_ = conn.Raw(func(any) error { return rerrors.Wrap(driver.ErrBadConn) })
			}

			closeErr := conn.Close()
			if releaseErr == nil {
				releaseErr = closeErr
			}
		})

		if releaseErr != nil {
			return rerrors.Wrap(releaseErr)
		}

		return nil
	}

	return release, lost, true, nil
}

func (s *cronJobsStorage) ReserveScheduledRun(
	ctx context.Context, serviceName, environment, name string, scheduledAt time.Time,
) (string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	defer func() { _ = tx.Rollback() }()

	queries := s.queries.WithTx(tx)
	lock := cron_jobs_queries.LockCronParams{ServiceName: serviceName, Environment: environment, Name: name}

	_, err = queries.LockCron(ctx, lock)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	slot := cron_jobs_queries.InsertCronSlotParams{
		ServiceName: serviceName, Environment: environment, Name: name, ScheduledAt: scheduledAt.UTC().Truncate(time.Minute),
	}

	_, err = queries.InsertCronSlot(ctx, slot)

	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}

	if err != nil {
		return "", rerrors.Wrap(err)
	}

	activeParams := cron_jobs_queries.HasActiveCronRunParams{
		ServiceName: serviceName,
		Environment: environment,
		Name:        name,
	}

	active, err := queries.HasActiveCronRun(ctx, activeParams)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	status := "running"
	if active {
		status = "skipped"
	}

	run := cron_jobs_queries.UpsertCronRunParams{
		ServiceName: serviceName, Environment: environment, Name: name, StartedAt: slot.ScheduledAt, Status: status,
	}
	if active {
		run.FinishedAt = sql.NullTime{Time: slot.ScheduledAt, Valid: true}
	}

	err = queries.UpsertCronRun(ctx, run)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	prune := cron_jobs_queries.PruneCronRunsParams{ServiceName: serviceName, Environment: environment, Name: name}

	err = queries.PruneCronRuns(ctx, prune)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	err = tx.Commit()
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	return status, nil
}

func (s *cronJobsStorage) FailStaleCronRuns(ctx context.Context) error {
	err := s.queries.FailStaleCronRuns(ctx)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}
