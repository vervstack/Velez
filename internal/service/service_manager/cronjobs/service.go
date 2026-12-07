package cronjobs

import (
	"context"
	"regexp"
	"sync"
	"time"

	"github.com/rs/zerolog/log"
	"go.redsock.ru/rerrors"
	"google.golang.org/protobuf/types/known/timestamppb"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
)

type Store interface {
	Upsert(job *velez_api.CronJob) error
	List() ([]*velez_api.CronJob, error)
	Get(serviceName, environment, name string) (*velez_api.CronJob, []*velez_api.CronRun, error)
	Delete(serviceName, environment, name string) error
	RecordRun(serviceName, environment, name string, run *velez_api.CronRun) error
}

type ClusterStore interface {
	Store
	ReserveScheduledRun(ctx context.Context, serviceName, environment, name string, scheduledAt time.Time) (string, error)
	FailStaleCronRuns(ctx context.Context) error
}

type RunExecutor interface {
	Run(ctx context.Context, job *velez_api.CronJob, started time.Time) (int32, error)
	ExecHook(ctx context.Context, environment string, hook *velez_api.CronHook) error
}

type ServiceImpl struct {
	store     func() Store
	isCluster func() bool
	executor  RunExecutor
	mu        sync.Mutex
	active    map[string]bool
}

var validName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)

const (
	statusRunning = "running"
	statusSkipped = "skipped"
	statusFailed  = "failed"
	statusOk      = "ok"
)

func New(store func() Store, executor RunExecutor, isCluster func() bool) *ServiceImpl {
	return &ServiceImpl{store: store, executor: executor, isCluster: isCluster, active: make(map[string]bool)}
}

func (s *ServiceImpl) Upsert(_ context.Context, job *velez_api.CronJob) error {
	if job == nil || !validName.MatchString(job.GetName()) ||
		!validName.MatchString(job.GetServiceName()) || job.GetImage() == "" {
		return rerrors.Wrap(errInvalidJob)
	}

	_, err := ParseSchedule(job.GetSchedule())
	if err != nil {
		return rerrors.Wrap(err)
	}

	for _, hook := range job.GetOnSuccess() {
		if hook == nil || hook.GetExec() == nil || hook.GetExec().GetContainerName() == "" ||
			len(hook.GetExec().GetCommand()) == 0 {
			return rerrors.Wrap(errInvalidJob)
		}
	}

	err = s.store().Upsert(job)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func (s *ServiceImpl) CreateCronJob(
	ctx context.Context, req *velez_api.CreateCronJob_Request,
) (*velez_api.CreateCronJob_Response, error) {
	err := s.Upsert(ctx, req.GetCronJob())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	resp := &velez_api.CreateCronJob_Response{CronJob: req.GetCronJob()}

	return resp, nil
}

func (s *ServiceImpl) ListCronJobs(
	_ context.Context, req *velez_api.ListCronJobs_Request,
) (*velez_api.ListCronJobs_Response, error) {
	jobs, err := s.store().List()
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	resp := &velez_api.ListCronJobs_Response{}

	for _, job := range jobs {
		if (req.GetServiceName() == "" || job.GetServiceName() == req.GetServiceName()) &&
			(req.GetEnvironment() == "" || job.GetEnvironment() == req.GetEnvironment()) {
			resp.CronJobs = append(resp.CronJobs, job)
		}
	}

	return resp, nil
}

func (s *ServiceImpl) GetCronJob(
	_ context.Context, req *velez_api.GetCronJob_Request,
) (*velez_api.GetCronJob_Response, error) {
	job, runs, err := s.store().Get(req.GetServiceName(), req.GetEnvironment(), req.GetName())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	if job == nil {
		return nil, rerrors.Wrap(errJobNotFound)
	}

	resp := &velez_api.GetCronJob_Response{CronJob: job, Runs: runs}

	return resp, nil
}

func (s *ServiceImpl) DeleteCronJob(
	_ context.Context, req *velez_api.DeleteCronJob_Request,
) (*velez_api.DeleteCronJob_Response, error) {
	err := s.store().Delete(req.GetServiceName(), req.GetEnvironment(), req.GetName())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return &velez_api.DeleteCronJob_Response{}, nil
}

func (s *ServiceImpl) RunCronJob(
	ctx context.Context, req *velez_api.RunCronJob_Request,
) (*velez_api.RunCronJob_Response, error) {
	job, _, err := s.store().Get(req.GetServiceName(), req.GetEnvironment(), req.GetName())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	if job == nil {
		return nil, rerrors.Wrap(errJobNotFound)
	}

	s.trigger(context.WithoutCancel(ctx), job, time.Now().UTC())

	return &velez_api.RunCronJob_Response{}, nil
}

func jobKey(job *velez_api.CronJob) string {
	return job.GetServiceName() + "\x00" + job.GetEnvironment() + "\x00" + job.GetName()
}

func (s *ServiceImpl) Start(ctx context.Context) {
	go s.scheduleLoop(ctx)
}

func (s *ServiceImpl) recoverStaleRuns(ctx context.Context) bool {
	store, ok := s.store().(ClusterStore)
	if !ok {
		return false
	}

	err := store.FailStaleCronRuns(ctx)
	if err != nil {
		log.Error().Err(err).Msg("error recovering stale cron runs")

		return false
	}

	return true
}

func (s *ServiceImpl) scheduleLoop(ctx context.Context) {
	wasCluster := false

	for {
		isCluster := s.isCluster()
		if isCluster && !wasCluster {
			wasCluster = s.recoverStaleRuns(ctx)
		}

		if !isCluster {
			wasCluster = false
		}

		now := time.Now().UTC()
		next := now.Truncate(time.Minute).Add(time.Minute)
		timer := time.NewTimer(time.Until(next))

		select {
		case <-ctx.Done():
			timer.Stop()

			return
		case <-timer.C:
		}

		if !time.Now().UTC().Truncate(time.Minute).Equal(next) {
			continue
		}

		jobs, err := s.store().List()
		if err != nil {
			log.Error().Err(err).Msg("error listing scheduled crons")

			continue
		}

		for _, job := range jobs {
			if job.GetIsDisabled() {
				continue
			}

			schedule, parseErr := ParseSchedule(job.GetSchedule())
			if parseErr != nil {
				log.Error().Err(parseErr).Msg("error parsing stored cron schedule")

				continue
			}

			if schedule.Next(next.Add(-time.Minute)).Equal(next) {
				s.trigger(ctx, job, next)
			}
		}
	}
}

func (s *ServiceImpl) trigger(ctx context.Context, job *velez_api.CronJob, now time.Time) {
	if s.isCluster() {
		s.triggerCluster(ctx, job, now)

		return
	}

	run := &velez_api.CronRun{Status: statusRunning, StartedAt: timestamppb.New(now)}
	key := jobKey(job)

	s.mu.Lock()

	if s.active[key] {
		s.mu.Unlock()

		run.Status = statusSkipped
		run.FinishedAt = timestamppb.Now()

		err := s.store().RecordRun(job.GetServiceName(), job.GetEnvironment(), job.GetName(), run)
		if err != nil {
			log.Error().Err(err).Msg("error recording skipped cron")
		}

		return
	}

	s.active[key] = true
	s.mu.Unlock()

	err := s.store().RecordRun(job.GetServiceName(), job.GetEnvironment(), job.GetName(), run)
	if err != nil {
		s.mu.Lock()
		delete(s.active, key)
		s.mu.Unlock()
		log.Error().Err(err).Msg("error recording cron start")

		return
	}

	go s.execute(ctx, job, run, key)
}

func (s *ServiceImpl) triggerCluster(ctx context.Context, job *velez_api.CronJob, now time.Time) {
	store, ok := s.store().(ClusterStore)
	if !ok {
		log.Error().Msg("cluster cron store unavailable")

		return
	}

	now = now.UTC().Truncate(time.Minute)

	status, err := store.ReserveScheduledRun(ctx, job.GetServiceName(), job.GetEnvironment(), job.GetName(), now)
	if err != nil {
		log.Error().Err(err).Msg("error reserving cron run")

		return
	}

	if status != statusRunning {
		return
	}

	run := &velez_api.CronRun{Status: status, StartedAt: timestamppb.New(now)}

	go s.execute(ctx, job, run, "")
}

func (s *ServiceImpl) execute(ctx context.Context, job *velez_api.CronJob, run *velez_api.CronRun, key string) {
	if key != "" {
		defer func() { s.mu.Lock(); delete(s.active, key); s.mu.Unlock() }()
	}

	exitCode, err := s.executor.Run(ctx, job, run.GetStartedAt().AsTime())

	run.FinishedAt = timestamppb.Now()
	if exitCode != 0 {
		run.ExitCode = &exitCode
	}

	switch {
	case err != nil:
		run.Status = statusFailed
		run.Error = err.Error()
	case exitCode != 0:
		run.Status = statusFailed
	default:
		run.Status = statusOk

		for _, hook := range job.GetOnSuccess() {
			hookErr := s.executor.ExecHook(ctx, job.GetEnvironment(), hook)
			if hookErr != nil {
				run.Error = hookErr.Error()

				break
			}
		}
	}

	err = s.store().RecordRun(job.GetServiceName(), job.GetEnvironment(), job.GetName(), run)
	if err != nil {
		log.Error().Err(err).Msg("error recording cron result")
	}
}
