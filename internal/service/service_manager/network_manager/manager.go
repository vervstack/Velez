package network_manager

import (
	"context"
	"strings"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/cluster_clients"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/tasks_queries"
)

type ClusterModeProbe interface {
	IsClusterMode() bool
}

// TaskEnqueuer is the slice of the jobs engine ConnectContainer and
// DisconnectContainer need to hand network changes of vervonomicon-backed
// services over to sync_vervonomicon.
type TaskEnqueuer interface {
	Enqueue(ctx context.Context, entityID, action string, initialContext any) (tasks_queries.VelezTask, error)
}

type NetworkServiceImpl struct {
	runtimes      container_runtime.RuntimeResolver
	vcn           cluster_clients.VervClosedNetworkClient
	clusterMode   ClusterModeProbe
	vervonomicons jobs.VervonomiconProvider
	jobsEngine    TaskEnqueuer
}

func New(
	runtimes container_runtime.RuntimeResolver,
	vcn cluster_clients.VervClosedNetworkClient,
	clusterMode ClusterModeProbe,
	vervonomicons jobs.VervonomiconProvider,
	jobsEngine TaskEnqueuer,
) *NetworkServiceImpl {
	return &NetworkServiceImpl{
		runtimes:      runtimes,
		vcn:           vcn,
		clusterMode:   clusterMode,
		vervonomicons: vervonomicons,
		jobsEngine:    jobsEngine,
	}
}

func (m *NetworkServiceImpl) GetStatus(
	ctx context.Context, _ *velez_api.GetNetworkStatus_Request,
) (*velez_api.GetNetworkStatus_Response, error) {
	_, err := m.vcn.ListNamespaces(ctx)
	isVcnConnected := err == nil

	providers := []*velez_api.NetworkProviderInfo{dockerProviderInfo()}
	if isVcnConnected {
		providers = append(providers, vcnProviderInfo())
	}

	return &velez_api.GetNetworkStatus_Response{
		IsClusterMode:  m.clusterMode.IsClusterMode(),
		IsVcnConnected: isVcnConnected,
		Providers:      providers,
	}, nil
}

func (m *NetworkServiceImpl) ListNetworks(
	ctx context.Context, req *velez_api.ListNetworks_Request,
) (*velez_api.ListNetworks_Response, error) {
	runtime, err := m.runtimes.Runtime(ctx, req.GetEnvironment())
	if err != nil {
		return nil, rerrors.Wrap(err, "error resolving environment")
	}

	infos, err := runtime.ListNetworks(ctx, req.GetIsForeignIncluded())
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing networks")
	}

	networks := make([]*velez_api.Network, 0, len(infos))
	for _, info := range infos {
		networks = append(networks, toProtoNetwork(info))
	}

	return &velez_api.ListNetworks_Response{Networks: networks}, nil
}

func (m *NetworkServiceImpl) GetNetwork(
	ctx context.Context, req *velez_api.GetNetwork_Request,
) (*velez_api.GetNetwork_Response, error) {
	runtime, err := m.runtimes.Runtime(ctx, req.GetEnvironment())
	if err != nil {
		return nil, rerrors.Wrap(err, "error resolving environment")
	}

	info, err := runtime.InspectNetwork(ctx, req.GetId())
	if err != nil {
		return nil, rerrors.Wrap(err, "error inspecting network")
	}

	return &velez_api.GetNetwork_Response{Network: toProtoNetwork(info)}, nil
}

func (m *NetworkServiceImpl) CreateNetwork(
	ctx context.Context, req *velez_api.CreateNetwork_Request,
) (*velez_api.CreateNetwork_Response, error) {
	name := strings.TrimSpace(req.GetName())
	if name == "" {
		return nil, rerrors.Wrap(user_errors.ErrNetworkNameEmpty)
	}

	runtime, err := m.runtimes.Runtime(ctx, req.GetEnvironment())
	if err != nil {
		return nil, rerrors.Wrap(err, "error resolving environment")
	}

	createReq := container_runtime.CreateNetworkRequest{
		Name:         name,
		IsInternal:   req.GetIsInternal(),
		IsIccEnabled: req.GetIsIccEnabled(),
	}

	info, err := runtime.CreateManagedNetwork(ctx, createReq)
	if err != nil {
		return nil, rerrors.Wrap(err, "error creating network")
	}

	return &velez_api.CreateNetwork_Response{Network: toProtoNetwork(info)}, nil
}

func (m *NetworkServiceImpl) DeleteNetwork(
	ctx context.Context, req *velez_api.DeleteNetwork_Request,
) (*velez_api.DeleteNetwork_Response, error) {
	runtime, err := m.runtimes.Runtime(ctx, req.GetEnvironment())
	if err != nil {
		return nil, rerrors.Wrap(err, "error resolving environment")
	}

	info, err := runtime.InspectNetwork(ctx, req.GetId())
	if err != nil {
		return nil, rerrors.Wrap(err, "error inspecting network")
	}

	if !info.IsManaged {
		return nil, rerrors.Wrap(user_errors.ErrNetworkNotManaged)
	}

	if len(info.Members) > 0 {
		return nil, rerrors.Wrap(user_errors.ErrNetworkNotEmpty)
	}

	err = runtime.RemoveNetwork(ctx, info.Id)
	if err != nil {
		return nil, rerrors.Wrap(err, "error removing network")
	}

	return &velez_api.DeleteNetwork_Response{}, nil
}

func (m *NetworkServiceImpl) ConnectContainer(
	ctx context.Context, req *velez_api.ConnectContainer_Request,
) (*velez_api.ConnectContainer_Response, error) {
	containerName := strings.TrimSpace(req.GetContainerName())
	if containerName == "" {
		return nil, rerrors.Wrap(user_errors.ErrNoSuchContainer)
	}

	runtime, err := m.runtimes.Runtime(ctx, req.GetEnvironment())
	if err != nil {
		return nil, rerrors.Wrap(err, "error resolving environment")
	}

	entry, err := m.dockerNetworkEntry(ctx, runtime, req.GetNetworkId(), req.GetAliases())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	handled, err := m.syncThroughVervonomicon(ctx, req.GetEnvironment(), containerName, entry, true)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	if handled {
		return &velez_api.ConnectContainer_Response{}, nil
	}

	attachReq := container_runtime.AttachContainerRequest{
		ContainerID: containerName,
		NetworkId:   req.GetNetworkId(),
		Aliases:     req.GetAliases(),
	}

	err = runtime.AttachContainer(ctx, attachReq)
	if err != nil {
		return nil, rerrors.Wrap(err, "error connecting container")
	}

	return &velez_api.ConnectContainer_Response{}, nil
}

func (m *NetworkServiceImpl) DisconnectContainer(
	ctx context.Context, req *velez_api.DisconnectContainer_Request,
) (*velez_api.DisconnectContainer_Response, error) {
	containerName := strings.TrimSpace(req.GetContainerName())
	if containerName == "" {
		return nil, rerrors.Wrap(user_errors.ErrNoSuchContainer)
	}

	runtime, err := m.runtimes.Runtime(ctx, req.GetEnvironment())
	if err != nil {
		return nil, rerrors.Wrap(err, "error resolving environment")
	}

	entry, err := m.dockerNetworkEntry(ctx, runtime, req.GetNetworkId(), nil)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	handled, err := m.syncThroughVervonomicon(ctx, req.GetEnvironment(), containerName, entry, false)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	if handled {
		return &velez_api.DisconnectContainer_Response{}, nil
	}

	err = runtime.DetachContainer(ctx, containerName, req.GetNetworkId())
	if err != nil {
		return nil, rerrors.Wrap(err, "error disconnecting container")
	}

	return &velez_api.DisconnectContainer_Response{}, nil
}

// dockerNetworkEntry resolves the requested network id to the logical network
// name the vervonomicon records.
func (m *NetworkServiceImpl) dockerNetworkEntry(
	ctx context.Context, runtime container_runtime.ContainerRuntime, networkId string, aliases []string,
) (verv.Network, error) {
	info, err := runtime.InspectNetwork(ctx, networkId)
	if err != nil {
		return verv.Network{}, rerrors.Wrap(err, "error inspecting network")
	}

	return verv.Network{Type: verv.NetworkTypeDocker, Name: info.Name, Aliases: aliases}, nil
}

// syncThroughVervonomicon routes a network change of a vervonomicon-backed
// service through the stored descriptor: the networks list is updated first,
// then sync_vervonomicon applies it. false means the container has no stored
// vervonomicon and the caller must use the direct docker path.
func (m *NetworkServiceImpl) syncThroughVervonomicon(
	ctx context.Context, environment, containerName string, entry verv.Network, isAttach bool,
) (bool, error) {
	if m.vervonomicons == nil || m.jobsEngine == nil {
		return false, nil
	}

	syncPayload, err := jobs.PrepareVervonomiconNetworkSync(
		ctx, m.vervonomicons, m.runtimes, environment, containerName, entry, isAttach)
	if err != nil {
		return false, rerrors.Wrap(err)
	}

	if syncPayload == nil {
		return false, nil
	}

	_, err = m.jobsEngine.Enqueue(ctx, syncPayload.ServiceName, jobs.SyncVervonomiconAction, syncPayload)
	if err != nil {
		return false, rerrors.Wrap(err, "error enqueuing sync_vervonomicon task")
	}

	return true, nil
}
