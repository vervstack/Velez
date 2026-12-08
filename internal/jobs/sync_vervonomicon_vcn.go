package jobs

import (
	"context"
	"strings"

	"github.com/docker/docker/api/types/container"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
	"go.vervstack.ru/Velez/internal/patterns"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon"
)

// PrepareVervonomiconVcnSync records the desired sidecar before starting sync.
// A nil payload means the service has no stored descriptor.
func PrepareVervonomiconVcnSync(
	ctx context.Context, provider VervonomiconProvider, runtimes container_runtime.RuntimeResolver,
	request *velez_api.ConnectService_Request,
) (*SyncVervonomiconPayload, error) {
	files, err := provider.Vervonomicons().Get(ctx, request.GetServiceName())
	if err != nil {
		return nil, rerrors.Wrap(err, "error reading stored vervonomicon")
	}

	if files == nil {
		return nil, nil
	}

	runtime, err := runtimes.Runtime(ctx, "")
	if err != nil {
		return nil, rerrors.Wrap(err, "error resolving container runtime")
	}

	listReq := &velez_api.ListSmerds_Request{}

	serviceContainers, err := runtime.ListContainers(ctx, listReq)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing service containers")
	}

	app, err := vervonomicon.SelectPrimaryServiceContainer(request.GetServiceName(), serviceContainers, false)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	if app == nil || len(app.Names) == 0 {
		return nil, rerrors.New("service has no primary app container")
	}

	descriptor, err := vervonomicon.MergeEnvironment(files, "")
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	if descriptor.Deployment.Sidecars == nil {
		files, err = seedVcnSidecars(ctx, runtime, files, app.ID)
		if err != nil {
			return nil, rerrors.Wrap(err)
		}

		descriptor, err = vervonomicon.MergeEnvironment(files, "")
		if err != nil {
			return nil, rerrors.Wrap(err)
		}
	}

	sidecarName := request.GetServiceName() + "-" + patterns.TailscaleSidecarSuffix
	launch := patterns.TailScaleContainerSidecar(request.GetServiceName())
	entry := verv.Sidecar{
		Name: sidecarName, Image: launch.Image, Role: verv.SidecarRoleMember,
		Vcn: &verv.SidecarVcn{
			Hostname: request.GetHostname(), LoginServer: request.GetLoginServerUrl(), NetworkId: request.GetNetworkId(),
			IsAuthKeyRequired: request.GetAuthKey() != "" && request.GetNetworkId() == "",
		},
	}
	sidecars := *descriptor.Deployment.Sidecars
	isFound := false

	for i := range sidecars {
		if sidecars[i].Name == sidecarName {
			sidecars[i] = entry
			isFound = true

			break
		}
	}

	if !isFound {
		sidecars = append(sidecars, entry)
	}

	files, err = vervonomicon.WithSidecars(files, "", sidecars)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	err = provider.Vervonomicons().Put(ctx, request.GetServiceName(), files)
	if err != nil {
		return nil, rerrors.Wrap(err, "error storing desired VCN sidecar")
	}

	upgradeReq := &velez_api.UpgradeSmerd_Request{Name: strings.TrimPrefix(app.Names[0], "/")}
	upgrade := &velez_api.UpgradeSmerdTaskPayload{UpgradeRequest: upgradeReq}

	payload := &SyncVervonomiconPayload{ServiceName: request.GetServiceName(), Upgrade: upgrade}
	if entry.Vcn.IsAuthKeyRequired {
		payload.VcnAuthKey = request.GetAuthKey()
		payload.VcnSidecarName = entry.Name
	}

	return payload, nil
}

func seedVcnSidecars(
	ctx context.Context, runtime container_runtime.ContainerRuntime, files map[string][]byte, appId string,
) (map[string][]byte, error) {
	all, err := runtime.ListAllContainers(ctx, 0)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing network group")
	}

	host, members, err := vervonomicon.NetworkGroup(all, appId)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	inspections := make([]container.InspectResponse, 0, len(members))
	for _, member := range members {
		info, found, inspectErr := runtime.InspectAny(ctx, member.ID)
		if inspectErr != nil {
			return nil, rerrors.Wrap(inspectErr, "error inspecting sidecar")
		}

		if !found {
			return nil, rerrors.New("sidecar disappeared during inspection")
		}

		inspections = append(inspections, info)
	}

	hostName := strings.TrimPrefix(host.Names[0], "/")

	result, err := vervonomicon.WithSidecarGroup(files, hostName, inspections, nil)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return result, nil
}
