package jobs

import (
	"context"
	"sort"
	"strconv"
	"strings"

	"github.com/docker/docker/api/types/container"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/domain/labels"
	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon"
)

var (
	errVcnSyncNotImplemented = rerrors.New("vcn network sync not implemented")
	errNetworkHostMissing    = rerrors.New("network namespace host container not found")
)

// networkSyncPlan is the both-ways reconcile of a container's docker network
// attachments against the vervonomicon's networks list: declared networks
// that are missing get connected, attached user-defined networks that are not
// declared get disconnected.
type networkSyncPlan struct {
	toConnect    []verv.Network
	toDisconnect []string
}

// planDockerNetworkSync is pure: desired is the descriptor's networks list,
// actualUserDefined the container's currently attached user-defined network
// names. Default bridge/host/none attachments are never disconnected, even if
// a caller passes them in. A vcn entry is rejected: applying closed-network
// attachments has no callable flow yet.
func planDockerNetworkSync(desired []verv.Network, actualUserDefined []string) (networkSyncPlan, error) {
	var plan networkSyncPlan

	desiredNames := make(map[string]struct{}, len(desired))

	for _, entry := range desired {
		if entry.Type == verv.NetworkTypeVcn {
			return networkSyncPlan{}, rerrors.Wrap(errVcnSyncNotImplemented)
		}

		if entry.Type != verv.NetworkTypeDocker {
			continue
		}

		desiredNames[entry.Name] = struct{}{}
	}

	actualNames := make(map[string]struct{}, len(actualUserDefined))

	for _, name := range actualUserDefined {
		if !isUserDefinedNetwork(name) {
			continue
		}

		actualNames[name] = struct{}{}

		if _, isDesired := desiredNames[name]; !isDesired {
			plan.toDisconnect = append(plan.toDisconnect, name)
		}
	}

	for _, entry := range desired {
		if entry.Type != verv.NetworkTypeDocker {
			continue
		}

		if _, isAttached := actualNames[entry.Name]; !isAttached {
			plan.toConnect = append(plan.toConnect, entry)
		}
	}

	sort.Slice(plan.toConnect, func(i, j int) bool { return plan.toConnect[i].Name < plan.toConnect[j].Name })
	sort.Strings(plan.toDisconnect)

	return plan, nil
}

// userDefinedNetworkNames lists the user-defined networks a container is
// attached to, sorted. Default bridge/host/none attachments are excluded.
func userDefinedNetworkNames(info container.InspectResponse) []string {
	if info.NetworkSettings == nil {
		return nil
	}

	names := make([]string, 0, len(info.NetworkSettings.Networks))

	for name := range info.NetworkSettings.Networks {
		if isUserDefinedNetwork(name) {
			names = append(names, name)
		}
	}

	sort.Strings(names)

	return names
}

// networkSyncTarget resolves which container's attachments the reconcile
// applies to: a container that shares another container's network namespace
// (container:<host>) delegates to the host, per
// docs/product-rules/service-updates.md.
func networkSyncTarget(
	ctx context.Context, runtime container_runtime.ContainerRuntime, info container.InspectResponse,
) (container.InspectResponse, error) {
	if info.HostConfig == nil {
		return info, nil
	}

	hostRef, isShared := strings.CutPrefix(string(info.HostConfig.NetworkMode), "container:")
	if !isShared {
		return info, nil
	}

	host, found, err := runtime.Inspect(ctx, hostRef)
	if err != nil {
		return container.InspectResponse{}, rerrors.Wrap(err, "error inspecting network namespace host")
	}

	if !found {
		return container.InspectResponse{}, rerrors.Wrap(errNetworkHostMissing)
	}

	return host, nil
}

type syncNetworksJob struct {
	storage  VervonomiconProvider
	runtimes container_runtime.RuntimeResolver
	payload  *SyncVervonomiconPayload
}

func (j *diffVervonomiconJob) adoptHaproxyNetworks(
	ctx context.Context, runtime container_runtime.ContainerRuntime, info container.InspectResponse,
) error {
	if info.Config.Labels[labels.HaproxyInstanceLabel] == "" {
		return nil
	}

	target, err := networkSyncTarget(ctx, runtime, info)
	if err != nil {
		return rerrors.Wrap(err)
	}

	p := j.payload
	environment := p.Upgrade.GetUpgradeRequest().GetEnvironment()

	files, err := j.storage.Vervonomicons().Get(ctx, p.ServiceName)
	if err != nil {
		return rerrors.Wrap(err, "error reading stored vervonomicon")
	}

	descriptor, err := vervonomicon.MergeEnvironment(files, environment)
	if err != nil {
		return rerrors.Wrap(err, "error parsing stored vervonomicon")
	}

	networks := descriptor.Deployment.Networks
	isChanged := false

	for _, actual := range vervonomicon.NetworksFromInspect(target) {
		if actual.Name == p.RemovedNetwork {
			continue
		}

		isFound := false

		for _, existing := range networks {
			if existing.Type == actual.Type && existing.Name == actual.Name {
				isFound = true

				break
			}
		}

		if !isFound {
			networks = append(networks, actual)
			isChanged = true
		}
	}

	if !isChanged {
		return nil
	}

	files, err = vervonomicon.WithNetworks(files, environment, networks)
	if err != nil {
		return rerrors.Wrap(err, "error updating adopted networks")
	}

	err = j.storage.Vervonomicons().Put(ctx, p.ServiceName, files)
	if err != nil {
		return rerrors.Wrap(err, "error storing adopted networks")
	}

	return nil
}

func (j *syncNetworksJob) Do(ctx context.Context) error {
	p := j.payload

	files, err := j.storage.Vervonomicons().Get(ctx, p.ServiceName)
	if err != nil {
		return rerrors.Wrap(err, "error reading stored vervonomicon")
	}

	if files == nil {
		return rerrors.Wrap(errVervonomiconMissing)
	}

	req := p.Upgrade.GetUpgradeRequest()

	descriptor, err := vervonomicon.MergeEnvironment(files, req.GetEnvironment())
	if err != nil {
		return rerrors.Wrap(err, "error parsing stored vervonomicon")
	}

	if descriptor.Deployment.Networks == nil {
		return nil
	}

	runtime, err := j.runtimes.Runtime(ctx, req.GetEnvironment())
	if err != nil {
		return rerrors.Wrap(err, "error resolving container runtime")
	}

	info, found, err := runtime.Inspect(ctx, req.GetName())
	if err != nil {
		return rerrors.Wrap(err, "error inspecting app container")
	}

	if !found || info.Config == nil {
		return rerrors.Wrap(errSyncContainerMissing)
	}

	target, err := networkSyncTarget(ctx, runtime, info)
	if err != nil {
		return rerrors.Wrap(err)
	}

	plan, err := planDockerNetworkSync(descriptor.Deployment.Networks, userDefinedNetworkNames(target))
	if err != nil {
		return rerrors.Wrap(err)
	}

	for _, entry := range plan.toConnect {
		connectReq := container_runtime.ConnectToNetworkRequest{
			ContainerID: target.ID,
			NetworkName: entry.Name,
			Aliases:     entry.Aliases,
		}

		err = runtime.ConnectToNetwork(ctx, connectReq)
		if err != nil {
			return rerrors.Wrapf(err, "error connecting container to network %q", entry.Name)
		}
	}

	if len(plan.toDisconnect) != 0 {
		err = runtime.DisconnectFromNetworks(ctx, target.ID, plan.toDisconnect)
		if err != nil {
			return rerrors.Wrap(err, "error disconnecting container from networks")
		}
	}

	return nil
}

// PrepareVervonomiconNetworkSync records a network attach/detach of a
// service's app container in the stored vervonomicon and returns the sync
// payload to enqueue. A nil payload means the service has no stored
// descriptor (or the container is not a primary app container) and the
// caller must use the legacy direct connect/disconnect path. When the stored
// descriptor predates network tracking, the desired list is seeded from the
// container's live attachments so the sync does not disconnect them.
func PrepareVervonomiconNetworkSync(
	ctx context.Context, provider VervonomiconProvider, runtimes container_runtime.RuntimeResolver,
	environment, containerName string, entry verv.Network, isAttach bool,
) (*SyncVervonomiconPayload, error) {
	runtime, err := runtimes.Runtime(ctx, environment)
	if err != nil {
		return nil, rerrors.Wrap(err, "error resolving container runtime")
	}

	info, found, err := runtime.Inspect(ctx, containerName)
	if err != nil {
		return nil, rerrors.Wrap(err, "error inspecting container")
	}

	if !found || info.Config == nil {
		return nil, nil
	}

	if info.Config.Labels[labels.Sidecar] == strconv.FormatBool(true) {
		return nil, nil
	}

	serviceName := labels.ServiceName(info.Config.Labels, []string{info.Name})

	isPrimary, err := isPrimaryAppContainer(ctx, runtime, serviceName, info.ID)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	if !isPrimary {
		return nil, nil
	}

	files, err := provider.Vervonomicons().Get(ctx, serviceName)
	if err != nil {
		return nil, rerrors.Wrap(err, "error reading stored vervonomicon")
	}

	if files == nil {
		return nil, nil
	}

	descriptor, err := vervonomicon.MergeEnvironment(files, environment)
	if err != nil {
		return nil, rerrors.Wrap(err, "error parsing stored vervonomicon")
	}

	networks := descriptor.Deployment.Networks
	if networks == nil {
		networks = vervonomicon.NetworksFromInspect(info)
	}

	if isAttach {
		networks = vervonomicon.UpsertNetwork(networks, entry)
	} else {
		networks = vervonomicon.RemoveNetwork(networks, entry.Type, entry.Name)
	}

	if networks == nil {
		networks = []verv.Network{}
	}

	files, err = vervonomicon.WithNetworks(files, environment, networks)
	if err != nil {
		return nil, rerrors.Wrap(err, "error updating desired networks")
	}

	err = provider.Vervonomicons().Put(ctx, serviceName, files)
	if err != nil {
		return nil, rerrors.Wrap(err, "error storing desired networks")
	}

	upgradeReq := &velez_api.UpgradeSmerd_Request{Name: serviceName, Environment: environment}
	upgrade := &velez_api.UpgradeSmerdTaskPayload{UpgradeRequest: upgradeReq}

	payload := &SyncVervonomiconPayload{ServiceName: serviceName, Upgrade: upgrade}
	if !isAttach && entry.Type == verv.NetworkTypeDocker {
		payload.RemovedNetwork = entry.Name
	}

	return payload, nil
}
