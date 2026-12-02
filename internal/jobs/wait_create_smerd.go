package jobs

import (
	"context"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/tasks_queries"
)

func waitForCreateSmerd(ctx context.Context, watcher taskWatcher, entityId string, baseline int64) error {
	for task := range watcher.WatchAfter(ctx, entityId, CreateSmerdAction, baseline) {
		switch task.Status {
		case tasks_queries.VelezTaskStatusDONE:
			return nil
		case tasks_queries.VelezTaskStatusFAILED:
			return rerrors.Wrap(user_errors.ErrTaskFailed, task.Error.String)
		default:
		}
	}

	err := ctx.Err()
	if err != nil {
		return rerrors.Wrap(err)
	}

	// WatchAfter closes its stream on storage errors. Read once to surface a
	// storage error when it persists, without accepting an unobserved result.
	_, err = watcher.Latest(ctx, entityId, CreateSmerdAction)
	if err != nil {
		return rerrors.Wrap(err, "error reading container deploy task")
	}

	return rerrors.Wrap(user_errors.ErrDeployWatchClosed)
}
