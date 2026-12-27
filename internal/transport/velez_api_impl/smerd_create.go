package velez_api_impl

import (
	"context"
	"encoding/json"
	"time"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service/public_api_guard"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/tasks_queries"
)

// createSmerdWatchTimeout bounds how long the synchronous CreateSmerd RPC
// blocks waiting for the create_smerd task to reach a terminal status. It's
// a safety net against the task engine ever getting stuck (e.g. the
// unmarshal-error-before-FinishTask bug fixed in internal/jobs/worker.go),
// not something normal operation should ever hit - sized loosely above the
// slowest observed real run (~17s for postgres:16 under full parallel
// Docker contention in the e2e suite).
const (
	createSmerdWatchTimeout = 60 * time.Second
)

func (impl *Impl) CreateSmerd(ctx context.Context, req *velez_api.CreateSmerd_Request) (*velez_api.Smerd, error) {
	err := public_api_guard.ValidateCreateSmerdRequest(req)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	// Environment is required and must resolve to a real environment.
	// create_smerd's createContainerJob re-resolves the suffix from the
	// persisted request at run time, but the entity id below has to fold it
	// in: velez.tasks is UNIQUE (entity_id, action), so keying on the bare
	// name alone would dedup two environments' same-named creates onto one
	// task. An empty suffix (the default single-environment node) leaves the
	// id as the bare name - unchanged from before.
	suffix, err := impl.resolveEnvironment(ctx, req.GetEnvironment())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	entityID := jobs.SmerdEntityID(suffix, req.GetName())

	initialContext := &velez_api.CreateSmerdTaskPayload{}
	initialContext.SetRequest(req)

	_, err = impl.jobsEngine.Enqueue(ctx, entityID, jobs.CreateSmerdAction, initialContext)
	if err != nil {
		return nil, rerrors.Wrap(err, "error enqueuing create_smerd task")
	}

	watchCtx, cancel := context.WithTimeout(ctx, createSmerdWatchTimeout)
	defer cancel()

	var finalTask tasks_queries.VelezTask

	for task := range impl.jobsEngine.Watch(watchCtx, entityID, jobs.CreateSmerdAction) {
		finalTask = task
	}

	isDone := finalTask.Status == tasks_queries.VelezTaskStatusDONE
	isFailed := finalTask.Status == tasks_queries.VelezTaskStatusFAILED

	if !isDone && !isFailed && watchCtx.Err() != nil {
		return nil, rerrors.Wrapf(
			watchCtx.Err(),
			"timed out waiting for create_smerd task, last status: %q",
			finalTask.Status,
		)
	}

	if finalTask.Status == tasks_queries.VelezTaskStatusFAILED {
		return nil, rerrors.Wrap(user_errors.ErrTaskFailed, finalTask.Error.String)
	}

	// Unmarshal only container_id rather than the full CreateSmerdTaskPayload -
	// narrower and avoids depending on the rest of the payload's shape.
	var result struct {
		ContainerId *string `json:"container_id,omitempty"`
	}

	err = json.Unmarshal(finalTask.Context.RawMessage, &result)
	if err != nil {
		return nil, rerrors.Wrap(err, "error unmarshaling task context")
	}

	var containerID string

	if result.ContainerId != nil {
		containerID = *result.ContainerId
	}

	smerd, err := inspectCreatedSmerd(ctx, impl.smerdService, req.GetEnvironment(), req.GetName(), containerID)
	if err != nil {
		return nil, rerrors.Wrap(err, "error inspecting smerd")
	}

	return smerd, nil
}

type smerdInspector interface {
	InspectSmerd(ctx context.Context, environment, contID string) (*velez_api.Smerd, error)
}

func inspectCreatedSmerd(
	ctx context.Context, inspector smerdInspector, environment, name, containerID string,
) (*velez_api.Smerd, error) {
	var (
		byName  *velez_api.Smerd
		lastErr error
	)

	if name != "" {
		var nameErr error

		byName, nameErr = inspector.InspectSmerd(ctx, environment, name)
		if nameErr == nil && byName.GetStatus() == velez_api.Smerd_running {
			return byName, nil
		}

		if nameErr != nil {
			lastErr = nameErr
		}
	}

	if containerID != "" {
		byID, idErr := inspector.InspectSmerd(ctx, environment, containerID)
		if idErr == nil && (byID.GetStatus() == velez_api.Smerd_running || byName == nil) {
			return byID, nil
		}

		if idErr != nil {
			lastErr = idErr
		}
	}

	if byName != nil {
		return byName, nil
	}

	return nil, rerrors.Wrap(lastErr, "error inspecting created smerd")
}
