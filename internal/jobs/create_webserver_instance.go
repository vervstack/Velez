package jobs

import (
	"context"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon/builtin"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
)

const (
	CreateWebServerAction = "create_webserver"

	webServerDescriptorName   = "webserver"
	webServerDescriptorVolume = "webserver-config"
)

type createWebServerHandler struct {
	dataStorage  storage.Storage
	vervServices service.VervServicesService
	jobsEngine   Engine
	runtimes     container_runtime.RuntimeResolver
	addressBook  service.AddressBook
	portManager  node_clients.PortManager
}

func NewCreateWebServerHandler(
	dataStorage storage.Storage,
	vervServices service.VervServicesService,
	jobsEngine Engine,
	runtimes container_runtime.RuntimeResolver,
	addressBook service.AddressBook,
	portManager node_clients.PortManager,
) TaskHandler {
	return &createWebServerHandler{
		dataStorage:  dataStorage,
		vervServices: vervServices,
		jobsEngine:   jobsEngine,
		runtimes:     runtimes,
		addressBook:  addressBook,
		portManager:  portManager,
	}
}

func (h *createWebServerHandler) Action() string {
	return CreateWebServerAction
}

func (h *createWebServerHandler) NewContext() TaskContext {
	return &velez_api.CreateWebServerTaskPayload{}
}

func (h *createWebServerHandler) BuildJobs(taskCtx TaskContext) []NamedJob {
	payload, ok := taskCtx.(*velez_api.CreateWebServerTaskPayload)
	if !ok {
		panic("create_webserver: BuildJobs called with mismatched TaskContext type")
	}

	req := payload.GetRequest()
	name := req.GetName()

	return []NamedJob{
		{
			Name: "record_deploy_baseline",
			Job:  &webServerDeployBaselineJob{jobsEngine: h.jobsEngine, payload: payload},
		},
		{
			Name: "seed_config_volume",
			Job:  &seedWebServerConfigJob{dataStorage: h.dataStorage, runtimes: h.runtimes, request: req},
		},
		{
			Name: "deploy_webserver",
			Job:  &deployWebServerJob{boxes: h.dataStorage.ResourceBoxes(), vervServices: h.vervServices, request: req},
		},
		{
			Name: "wait_webserver",
			Job: &waitWebServerJob{
				jobsEngine: h.jobsEngine,
				payload:    payload,
				remove: removeWebServerJob{
					vervServices: h.vervServices,
					runtimes:     h.runtimes,
					portManager:  h.portManager,
					name:         name,
					environment:  req.GetEnvironment(),
				},
			},
		},
		{
			Name: stepSyncAddresses,
			Job:  &syncAddressesJob{addressBook: h.addressBook, root: staticRootService(name)},
		},
	}
}

type webServerDeployBaselineJob struct {
	jobsEngine taskWatcher
	payload    *velez_api.CreateWebServerTaskPayload
}

func (j *webServerDeployBaselineJob) Do(ctx context.Context) error {
	req := j.payload.GetRequest()

	return recordDeployBaseline(ctx, j.jobsEngine, j.payload, SmerdEntityID(req.GetEnvironment(), req.GetName()))
}

type deployWebServerJob struct {
	boxes        vervonomicon.BoxLookup
	vervServices service.VervServicesService
	request      *velez_api.CreateWebServer_Request
}

func (j *deployWebServerJob) Do(ctx context.Context) error {
	descriptor, err := webServerDescriptor(j.request)
	if err != nil {
		return rerrors.Wrap(err)
	}

	resolver := vervonomicon.NewBoxResolver(j.boxes)

	smerdReq, err := resolver.ResolveRequest(ctx, descriptor, j.request.GetEnvironment(), "")
	if err != nil {
		return rerrors.Wrap(err, "error resolving WebServer deploy request")
	}

	name := j.request.GetName()

	smerdReq.Labels[labels.VervServiceLabel] = name
	smerdReq.Labels[labels.DisplayNameLabel] = name
	smerdReq.Labels[labels.WebServerInstanceLabel] = name
	smerdReq.Labels[labels.ServiceTypeLabel] = "WebServer"

	deployReq := domain.CreateDeployReq{
		ServiceName:    name,
		DisplayName:    name,
		VervDescriptor: &descriptor,
		LaunchSmerd:    domain.LaunchSmerd{CreateSmerd_Request: smerdReq},
	}

	err = j.vervServices.CreateNewDeploy(ctx, deployReq)
	if err != nil {
		return rerrors.Wrap(err, "error creating WebServer deploy")
	}

	return nil
}

func webServerDescriptor(req *velez_api.CreateWebServer_Request) (verv.Descriptor, error) {
	files, err := builtin.Read(webServerDescriptorName)
	if err != nil {
		return verv.Descriptor{}, rerrors.Wrap(err, "error reading WebServer descriptor")
	}

	descriptor, err := vervonomicon.MergeEnvironment(files, req.GetEnvironment())
	if err != nil {
		return verv.Descriptor{}, rerrors.Wrap(err, "error merging WebServer environment overlay")
	}

	descriptor.Source = verv.SourceKindBuiltin
	descriptor.Index.Service.Name = req.GetName()

	app := &descriptor.Deployment.App
	if req.GetImage() != "" {
		app.Image = req.GetImage()
	}

	for i := range app.Ports {
		port := &app.Ports[i]
		switch {
		case port.Port == domain.WebServerHTTPPort && req.HttpPort != nil:
			port.ExposeTo = int(req.GetHttpPort())
		case port.Port == domain.WebServerHTTPSPort && req.HttpsPort != nil:
			port.ExposeTo = int(req.GetHttpsPort())
		}
	}

	volumeNames := map[string]string{webServerDescriptorVolume: domain.WebServerConfigVolumeName(req.GetName())}
	renameDescriptorVolumes(&descriptor, volumeNames)

	return descriptor, nil
}

type waitWebServerJob struct {
	jobsEngine taskWatcher
	payload    *velez_api.CreateWebServerTaskPayload
	remove     removeWebServerJob
	hasFailed  bool
}

func (j *waitWebServerJob) Do(ctx context.Context) error {
	req := j.payload.GetRequest()

	err := waitForSmerdDeployAfter(
		ctx, j.jobsEngine, req.GetEnvironment(), req.GetName(), j.payload.GetDeployBaselineTaskId(),
	)

	j.hasFailed = rerrors.Is(err, user_errors.ErrTaskFailed)

	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

// A failed child has finished rolling back its Docker resources. Remove the
// now-empty service reservation so the user can retry with the same config.
func (j *waitWebServerJob) Rollback(ctx context.Context) error {
	if !j.hasFailed {
		return nil
	}

	return j.remove.Do(ctx)
}
