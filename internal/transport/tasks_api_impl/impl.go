package tasks_api_impl

import (
	"context"
	"net/http"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"github.com/rs/zerolog/log"
	"go.redsock.ru/rerrors"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/timestamppb"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/service/public_api_guard"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/jobs_queries"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/tasks_queries"
)

type ServiceUpgradeWatcher interface {
	Watch(ctx context.Context, serviceName string) <-chan jobs.ServiceUpgradeSnapshot
}

type Impl struct {
	velez_api.UnimplementedTasksApiServer

	jobsEngine     jobs.Engine
	vervServices   service.VervServicesService
	upgradeWatcher ServiceUpgradeWatcher
	provisioning   service.ProvisioningService
}

func New(
	jobsEngine jobs.Engine,
	vervServices service.VervServicesService,
	upgradeWatcher ServiceUpgradeWatcher,
	provisioning service.ProvisioningService,
) *Impl {
	return &Impl{
		jobsEngine:     jobsEngine,
		vervServices:   vervServices,
		upgradeWatcher: upgradeWatcher,
		provisioning:   provisioning,
	}
}

func (impl *Impl) Register(server grpc.ServiceRegistrar) {
	velez_api.RegisterTasksApiServer(server, impl)
}

func (impl *Impl) Gateway(
	ctx context.Context,
	endpoint string,
	opts ...grpc.DialOption,
) (route string, handler http.Handler) {
	gwHttpMux := runtime.NewServeMux()

	err := velez_api.RegisterTasksApiHandlerFromEndpoint(
		ctx,
		gwHttpMux,
		endpoint,
		opts,
	)
	if err != nil {
		log.Error().Err(err).Msg("error registering grpc2http handler")
	}

	return "/api/tasks/", gwHttpMux
}

func (impl *Impl) WatchTask(
	req *velez_api.WatchTask_Request,
	stream velez_api.TasksApi_WatchTaskServer,
) error {
	ctx := stream.Context()

	for task := range impl.jobsEngine.Watch(ctx, req.GetEntityId(), req.GetAction()) {
		jobStatuses, err := impl.jobsEngine.ListJobs(ctx, task)
		if err != nil {
			return rerrors.Wrap(err, "error listing task jobs")
		}

		status := taskToProto(task, jobStatuses)
		if req.GetAction() == jobs.BootstrapVcnSidecarAction && status.GetStatus() == velez_api.TaskStatus_DONE {
			id, publishedPort, resultErr := jobs.BootstrapSidecarResult(task)
			if resultErr != nil {
				return rerrors.Wrap(resultErr)
			}

			status.ContainerId = &id
			if publishedPort != 0 {
				status.PublishedPort = &publishedPort
			}
		}

		err = stream.Send(status)
		if err != nil {
			return rerrors.Wrap(err, "error sending task to stream")
		}
	}

	return nil
}

// CreateSmerdStream is an additive streaming pilot alongside VelezAPI's
// existing unary CreateSmerd: it enqueues the same create_smerd task
// (dedup'd on the same (entity_id, action) key the unary RPC uses - the
// environment's suffix folded into the smerd name, see jobs.SmerdEntityID)
// and forwards TaskStatus updates as the task progresses, instead of
// blocking until it completes. The unary CreateSmerd stays untouched.
func (impl *Impl) CreateSmerdStream(
	req *velez_api.CreateSmerd_Request,
	stream velez_api.TasksApi_CreateSmerdStreamServer,
) error {
	ctx := stream.Context()

	err := public_api_guard.ValidateCreateSmerdRequest(req)
	if err != nil {
		return rerrors.Wrap(err)
	}

	suffix, err := impl.vervServices.ResolveEnvironmentSuffix(ctx, req.GetEnvironment())
	if err != nil {
		return rerrors.Wrap(err, "error resolving environment")
	}

	entityID := jobs.SmerdEntityID(suffix, req.GetName())

	initialContext := &velez_api.CreateSmerdTaskPayload{}
	initialContext.SetRequest(req)

	_, err = impl.jobsEngine.Enqueue(ctx, entityID, jobs.CreateSmerdAction, initialContext)
	if err != nil {
		return rerrors.Wrap(err, "error enqueuing create_smerd task")
	}

	for task := range impl.jobsEngine.Watch(ctx, entityID, jobs.CreateSmerdAction) {
		var jobStatuses []jobs.JobStatus

		jobStatuses, err = impl.jobsEngine.ListJobs(ctx, task)
		if err != nil {
			return rerrors.Wrap(err, "error listing task jobs")
		}

		err = stream.Send(taskToProto(task, jobStatuses))
		if err != nil {
			return rerrors.Wrap(err, "error sending task to stream")
		}
	}

	return nil
}

func (impl *Impl) WatchServiceUpgrade(
	req *velez_api.WatchServiceUpgrade_Request,
	stream velez_api.TasksApi_WatchServiceUpgradeServer,
) error {
	if req.GetServiceName() == "" {
		return rerrors.Wrap(user_errors.ErrServiceNameRequiredToFind)
	}

	for snapshot := range impl.upgradeWatcher.Watch(stream.Context(), req.GetServiceName()) {
		err := stream.Send(snapshotToProto(snapshot))
		if err != nil {
			return rerrors.Wrap(err, "error sending service upgrade status to stream")
		}
	}

	return nil
}

func snapshotToProto(snapshot jobs.ServiceUpgradeSnapshot) *velez_api.TaskStatus {
	if !snapshot.Task.Valid {
		return &velez_api.TaskStatus{Status: velez_api.TaskStatus_PENDING}
	}

	return taskToProto(snapshot.Task.V, snapshot.Jobs)
}

func (impl *Impl) DismissTask(
	ctx context.Context,
	req *velez_api.DismissTask_Request,
) (*velez_api.DismissTask_Response, error) {
	err := impl.provisioning.Dismiss(ctx, req.GetEntityId(), req.GetAction())
	if err != nil {
		return nil, rerrors.Wrap(err, "error dismissing task")
	}

	resp := &velez_api.DismissTask_Response{}

	return resp, nil
}

func taskToProto(task tasks_queries.VelezTask, jobStatuses []jobs.JobStatus) *velez_api.TaskStatus {
	out := &velez_api.TaskStatus{
		Status:    taskStatusToProto(task.Status),
		UpdatedAt: timestamppb.New(task.UpdatedAt),
		TaskId:    task.ID,
		Jobs:      jobStatusesToProto(jobStatuses),
	}

	if task.Error.Valid {
		out.Error = &task.Error.String
	}

	return out
}

func jobStatusesToProto(statuses []jobs.JobStatus) []*velez_api.TaskStatus_JobStatus {
	out := make([]*velez_api.TaskStatus_JobStatus, len(statuses))
	for i, s := range statuses {
		out[i] = &velez_api.TaskStatus_JobStatus{
			Name:   s.Name,
			Status: jobStatusToProto(s.Status),
		}
	}

	return out
}

func jobStatusToProto(status jobs_queries.VelezJobStatus) velez_api.TaskStatus_Status {
	switch status {
	case jobs_queries.VelezJobStatusRUNNING:
		return velez_api.TaskStatus_RUNNING
	case jobs_queries.VelezJobStatusDONE:
		return velez_api.TaskStatus_DONE
	case jobs_queries.VelezJobStatusFAILED:
		return velez_api.TaskStatus_FAILED
	default:
		return velez_api.TaskStatus_PENDING // includes the zero value "" = not started yet
	}
}

func taskStatusToProto(status tasks_queries.VelezTaskStatus) velez_api.TaskStatus_Status {
	switch status {
	case tasks_queries.VelezTaskStatusPENDING:
		return velez_api.TaskStatus_PENDING
	case tasks_queries.VelezTaskStatusRUNNING:
		return velez_api.TaskStatus_RUNNING
	case tasks_queries.VelezTaskStatusDONE:
		return velez_api.TaskStatus_DONE
	case tasks_queries.VelezTaskStatusFAILED:
		return velez_api.TaskStatus_FAILED
	default:
		return velez_api.TaskStatus_UNKNOWN
	}
}
