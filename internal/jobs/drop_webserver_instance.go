package jobs

import (
	"context"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/clients/node_clients/docker/dockerutils/parser"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
)

const (
	DropWebServerAction = "drop_webserver"
)

type dropWebServerHandler struct {
	dataStorage  storage.Storage
	vervServices service.VervServicesService
	runtimes     container_runtime.RuntimeResolver
	portManager  node_clients.PortManager
}

func NewDropWebServerHandler(
	dataStorage storage.Storage,
	vervServices service.VervServicesService,
	runtimes container_runtime.RuntimeResolver,
	portManager node_clients.PortManager,
) TaskHandler {
	return &dropWebServerHandler{
		dataStorage: dataStorage, vervServices: vervServices, runtimes: runtimes, portManager: portManager,
	}
}

func (h *dropWebServerHandler) Action() string {
	return DropWebServerAction
}

func (h *dropWebServerHandler) NewContext() TaskContext {
	return &velez_api.DropWebServerTaskPayload{}
}

func (h *dropWebServerHandler) BuildJobs(taskCtx TaskContext) []NamedJob {
	payload, ok := taskCtx.(*velez_api.DropWebServerTaskPayload)
	if !ok {
		panic("drop_webserver: BuildJobs called with mismatched TaskContext type")
	}

	if payload.GetIsBound() || payload.GetAdoptedContainerId() != "" {
		job := &detachWebServerJob{
			dataStorage: h.dataStorage, vervServices: h.vervServices, runtimes: h.runtimes, payload: payload,
		}

		return []NamedJob{{Name: "detach_webserver", Job: job}}
	}

	job := &removeWebServerJob{
		vervServices: h.vervServices,
		runtimes:     h.runtimes,
		portManager:  h.portManager,
		name:         payload.GetName(),
		environment:  payload.GetEnvironment(),
	}

	return []NamedJob{{Name: "remove_service", Job: job}}
}

type removeWebServerJob struct {
	vervServices service.VervServicesService
	runtimes     container_runtime.RuntimeResolver
	portManager  node_clients.PortManager
	name         string
	environment  string
}

func (j *removeWebServerJob) Do(ctx context.Context) error {
	runtime, err := j.runtimes.Runtime(ctx, j.environment)
	if err != nil {
		return rerrors.Wrap(err, "error resolving WebServer runtime")
	}

	req := &velez_api.ListSmerds_Request{Label: map[string]string{labels.VervServiceLabel: j.name}}

	containers, err := runtime.ListContainers(ctx, req)
	if err != nil {
		return rerrors.Wrap(err, "error listing WebServer containers")
	}

	var ports []uint32

	for _, summary := range containers {
		if summary.Labels[labels.WebServerInstanceLabel] != j.name {
			return rerrors.Wrap(user_errors.ErrWebServerNotFound)
		}

		info, found, inspectErr := runtime.Inspect(ctx, summary.ID)
		if inspectErr != nil {
			return rerrors.Wrap(inspectErr, "error inspecting WebServer container")
		}

		if found && info.HostConfig != nil {
			for _, port := range parser.ToPortsFromInspect(info) {
				if port.GetExposedTo() != 0 {
					ports = append(ports, port.GetExposedTo())
				}
			}
		}
	}

	removeReq := domain.RemoveServiceReq{Name: j.name, DropRunningInstances: true, Environment: j.environment}

	err = j.vervServices.Remove(ctx, removeReq)
	if err != nil {
		return rerrors.Wrap(err, "error removing WebServer service")
	}

	j.portManager.UnlockPorts(ports)

	return nil
}

type detachWebServerJob struct {
	dataStorage  storage.Storage
	vervServices service.VervServicesService
	runtimes     container_runtime.RuntimeResolver
	payload      *velez_api.DropWebServerTaskPayload
}

func (j *detachWebServerJob) Do(ctx context.Context) error {
	p := j.payload
	if p.GetIsBound() {
		req := domain.RemoveServiceReq{Name: p.GetName(), Environment: p.GetEnvironment()}

		err := j.vervServices.Remove(ctx, req)
		if err != nil {
			return rerrors.Wrap(err)
		}

		return nil
	}

	runtime, err := j.runtimes.Runtime(ctx, p.GetEnvironment())
	if err != nil {
		return rerrors.Wrap(err)
	}

	info, found, err := runtime.Inspect(ctx, p.GetAdoptedContainerId())
	if err != nil {
		return rerrors.Wrap(err)
	}

	if found {
		if info.Config == nil || info.Config.Labels[labels.WebServerInstanceLabel] != p.GetName() ||
			info.Config.Labels[labels.WebServerOriginalIdLabel] == "" {
			return rerrors.Wrap(user_errors.ErrWebServerNotFound)
		}

		// Managed inspection returns the logical name. Use the literal Docker name for the swap.
		source, exists, inspectErr := runtime.InspectAny(ctx, info.ID)
		if inspectErr != nil {
			return rerrors.Wrap(inspectErr)
		}

		if !exists {
			return rerrors.Wrap(user_errors.ErrWebServerNotFound)
		}

		err = replaceWebServerLabels(ctx, runtime, source, nil, info.Config.Labels[labels.WebServerOriginalIdLabel])
		if err != nil {
			return rerrors.Wrap(err)
		}
	}

	err = j.dataStorage.Services().Delete(ctx, p.GetName())
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}
