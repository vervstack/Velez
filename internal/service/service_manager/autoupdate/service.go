package autoupdate

import (
	"context"
	"sync/atomic"

	"go.redsock.ru/rerrors"

	"github.com/docker/docker/client"

	"go.vervstack.ru/Velez/internal/storage/postgres/generated/tasks_queries"
)

type TaskEnqueuer interface {
	Enqueue(ctx context.Context, entityID, action string, initialContext any) (tasks_queries.VelezTask, error)
}

type Worker interface {
	Start(ctx context.Context) error
	Stop() error
	SetPeriod(seconds int64)
}

type workerSettings struct {
	isEnabled     bool
	periodSeconds int64
}

type AutoUpdateServiceImpl struct {
	dockerAPI    client.APIClient
	jobsEngine   TaskEnqueuer
	worker       Worker
	lifecycleCtx context.Context
	settings     atomic.Pointer[workerSettings]
}

func New(
	ctx context.Context,
	dockerAPI client.APIClient,
	jobsEngine TaskEnqueuer,
	worker Worker,
) *AutoUpdateServiceImpl {
	return &AutoUpdateServiceImpl{
		dockerAPI:    dockerAPI,
		jobsEngine:   jobsEngine,
		worker:       worker,
		lifecycleCtx: ctx,
	}
}

func (s *AutoUpdateServiceImpl) ApplySettings(_ context.Context, isEnabled bool, periodSeconds int64) error {
	periodSeconds = max(1, periodSeconds)

	s.worker.SetPeriod(periodSeconds)

	var err error

	if isEnabled {
		err = s.worker.Start(s.lifecycleCtx)
	} else {
		err = s.worker.Stop()
	}

	if err != nil {
		return rerrors.Wrap(err)
	}

	current := &workerSettings{isEnabled: isEnabled, periodSeconds: periodSeconds}
	s.settings.Store(current)

	return nil
}

func (s *AutoUpdateServiceImpl) WorkerSettings() (isEnabled bool, periodSeconds int64) {
	current := s.settings.Load()
	if current == nil {
		return false, 0
	}

	return current.isEnabled, current.periodSeconds
}
