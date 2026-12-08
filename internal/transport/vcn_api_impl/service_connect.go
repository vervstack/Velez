package vcn_api_impl

import (
	"context"
	"encoding/json"
	"time"

	"go.redsock.ru/rerrors"
	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/tasks_queries"
)

// connectServiceWatchTimeout bounds how long the synchronous ConnectService
// RPC blocks waiting for the connect_service_to_vpn task to reach a terminal
// status. Same safety-net rationale as createSmerdWatchTimeout/
// assembleConfigWatchTimeout - not something normal operation should ever
// hit.
const (
	connectServiceWatchTimeout = 60 * time.Second
)

func (impl *Impl) ConnectService(ctx context.Context, req *velez_api.ConnectService_Request) (
	*velez_api.ConnectService_Response, error,
) {
	initialContext := &velez_api.ConnectServiceToVpnTaskPayload{
		ServiceName:             req.GetServiceName(),
		ResolveServiceContainer: req.GetResolveServiceContainer(),
	}
	if req != nil {
		initialContext.Hostname = req.Hostname
		initialContext.NetworkId = req.NetworkId
	}

	if initialContext.GetNetworkId() == "" {
		if req != nil {
			initialContext.ClientKey = req.AuthKey
			initialContext.LoginServerUrl = req.LoginServerUrl
		}
	} else {
		nodeName, err := impl.networks.CurrentNode(ctx)
		if err != nil {
			return nil, rerrors.Wrap(err, "error identifying the VPN sidecar's node")
		}

		initialContext.NodeName = nodeName
	}

	action := jobs.ConnectServiceToVpnAction

	var payload jobs.TaskContext = initialContext

	if impl.vervonomicon.Storage != nil && impl.vervonomicon.Runtimes != nil {
		syncPayload, prepareErr := jobs.PrepareVervonomiconVcnSync(
			ctx, impl.vervonomicon.Storage, impl.vervonomicon.Runtimes, req,
		)
		if prepareErr != nil {
			return nil, rerrors.Wrap(prepareErr, "error preparing VPN sidecar sync")
		}

		if syncPayload != nil {
			action = jobs.SyncVervonomiconAction
			payload = syncPayload
		}
	}

	enqueued, err := impl.jobsEngine.Enqueue(ctx, req.GetServiceName(), action, payload)
	if err != nil {
		return nil, rerrors.Wrap(err, "error enqueuing connect_service_to_vpn task")
	}

	if action == jobs.ConnectServiceToVpnAction && initialContext.GetNetworkId() != "" {
		var queued velez_api.ConnectServiceToVpnTaskPayload

		err = json.Unmarshal(enqueued.Context.RawMessage, &queued)
		if err != nil {
			return nil, rerrors.Wrap(err, "error reading queued VPN connection")
		}

		if queued.GetNetworkId() != initialContext.GetNetworkId() || queued.GetNodeName() != initialContext.GetNodeName() {
			return nil, rerrors.Wrap(user_errors.ErrVcnConnectionInProgress)
		}
	}

	watchCtx, cancel := context.WithTimeout(ctx, connectServiceWatchTimeout)
	defer cancel()

	var finalTask tasks_queries.VelezTask

	for task := range impl.jobsEngine.Watch(watchCtx, req.GetServiceName(), action) {
		finalTask = task
	}

	isDone := finalTask.Status == tasks_queries.VelezTaskStatusDONE
	isFailed := finalTask.Status == tasks_queries.VelezTaskStatusFAILED

	if !isDone && !isFailed && watchCtx.Err() != nil {
		return nil, rerrors.Wrapf(
			watchCtx.Err(),
			"timed out waiting for connect_service_to_vpn task, last status: %q",
			finalTask.Status,
		)
	}

	if finalTask.Status == tasks_queries.VelezTaskStatusFAILED {
		return nil, rerrors.Wrap(user_errors.ErrTaskFailed, finalTask.Error.String)
	}

	return &velez_api.ConnectService_Response{}, nil
}
