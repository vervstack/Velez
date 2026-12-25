package jobs

import (
	"context"
	"slices"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

// registerRootAccessor is set when the service container is a member of a
// network group other than its root. container_name/container_id of the
// payload then name the service, and the root is recreated as a sidecar.
type registerRootAccessor interface {
	GetRootContainerId() string
	GetRootContainerName() string
	GetPreviousRootContainerId() string
}

// registerSidecarNames are the group members the task adopts besides the
// service. serviceName is empty when the root is the service. Single-node mode
// recreates every unregistered sidecar, the service among them; cluster mode
// only binds, so the root joins the bound members and the service leaves them.
func registerSidecarNames(
	plan networkGroupPlan, rootName, serviceName string, isStatefull bool,
) ([]string, error) {
	isRootService := serviceName == "" || serviceName == rootName
	if isRootService {
		return plan.SidecarNames, nil
	}

	isServiceAdoptable := !plan.IsRootRegistered && slices.Contains(plan.SidecarNames, serviceName)
	if !isServiceAdoptable {
		return nil, rerrors.Wrap(user_errors.ErrContainerAlreadyLinked, serviceName)
	}

	if !isStatefull {
		return plan.SidecarNames, nil
	}

	names := make([]string, 0, len(plan.SidecarNames))

	names = append(names, rootName)

	for _, name := range plan.SidecarNames {
		if name != serviceName {
			names = append(names, name)
		}
	}

	return names, nil
}

// switchRoleNames are the containers of a root switch: another member of the group becomes the network root and
// the old root rejoins it. Service is the container that becomes the service.
type switchRoleNames struct {
	OldRoot string
	NewRoot string
	Service string
}

// switchSidecarNames are the group members a root switch adopts besides the new root. Single-node mode recreates
// every one of them, the service among them; cluster mode only binds, so the old and the new root join the bound
// members and the service leaves them.
func switchSidecarNames(plan networkGroupPlan, names switchRoleNames, isStatefull bool) ([]string, error) {
	if plan.IsRootRegistered {
		return nil, rerrors.Wrap(user_errors.ErrContainerAlreadyLinked, names.OldRoot)
	}

	isServiceAdoptable := names.Service == names.OldRoot || slices.Contains(plan.SidecarNames, names.Service)
	isNewRootAdoptable := slices.Contains(plan.SidecarNames, names.NewRoot)

	if !isNewRootAdoptable || !isServiceAdoptable {
		return nil, rerrors.Wrap(user_errors.ErrContainerAlreadyLinked, names.Service)
	}

	members := make([]string, 0, len(plan.SidecarNames)+1)

	members = append(members, names.OldRoot)
	members = append(members, plan.SidecarNames...)

	excluded := names.NewRoot
	if isStatefull {
		excluded = names.Service
	}

	return slices.DeleteFunc(members, func(name string) bool { return name == excluded }), nil
}

// registerSidecarGroup is the group recreate_sidecars works on for a register
// task: the network root is the recreated root, not the service container.
type registerSidecarGroup struct {
	payload *velez_api.RegisterContainerTaskPayload
}

func (g registerSidecarGroup) GetEnvironment() string {
	return g.payload.GetEnvironment()
}

func (g registerSidecarGroup) GetServiceName() string {
	return g.payload.GetServiceName()
}

func (g registerSidecarGroup) GetContainerName() string {
	if g.payload.GetRootContainerName() != "" {
		return g.payload.GetRootContainerName()
	}

	return g.payload.GetContainerName()
}

func (g registerSidecarGroup) GetSidecarContainerNames() []string {
	return g.payload.GetSidecarContainerNames()
}

func (g registerSidecarGroup) GetServiceMemberName() string {
	if g.payload.GetRootContainerName() == "" {
		return ""
	}

	return g.payload.GetContainerName()
}

func (g registerSidecarGroup) GetPattern() velez_api.ServicePattern {
	return g.payload.GetPattern()
}

func (g registerSidecarGroup) GetTargetImage() string {
	return g.payload.GetTargetImage()
}

func (g registerSidecarGroup) GetImageTag() string {
	return g.payload.GetImageTag()
}

func (g registerSidecarGroup) GetBindMountLinks() []*velez_api.RegisterContainer_Request_BindMountLink {
	return g.payload.GetBindMountLinks()
}

func replaceRootPortsOf(req any) bool {
	withFlag, ok := req.(interface{ GetReplaceRootPorts() bool })

	return ok && withFlag.GetReplaceRootPorts()
}

// rootUpgradeRequest is the register request for a network root that is not
// the service: its published ports and volumes stay as they are.
type rootUpgradeRequest struct {
	serviceName string
	containerID string
	ports       []*velez_api.Port
	keepPorts   bool
	links       []*bindMountLink
}

func (r rootUpgradeRequest) GetServiceName() string {
	return r.serviceName
}

func (r rootUpgradeRequest) GetKeepPortMapping() bool {
	return r.keepPorts
}

func (r rootUpgradeRequest) GetPorts() []*velez_api.Port {
	return r.ports
}

func (r rootUpgradeRequest) GetBindMountLinks() []*bindMountLink {
	return r.links
}

func (r rootUpgradeRequest) GetContainerId() string {
	return r.containerID
}

// recreateRootAsSidecar recreates the network root as a labelled sidecar of
// the service, which is another member of its group. The service container is
// recreated later by recreate_sidecars, joined to the new root.
func (j *recreateWithLabelsJob) recreateRootAsSidecar(ctx context.Context) error {
	runtime, err := j.runtimes.Runtime(ctx, j.req.GetEnvironment())
	if err != nil {
		return rerrors.Wrap(err, "error resolving container runtime")
	}

	info, found, err := runtime.InspectAny(ctx, j.root.GetRootContainerId())
	if err != nil {
		return rerrors.Wrap(err, "error inspecting network root")
	}

	if !found || info.Config == nil {
		return rerrors.Wrap(user_errors.ErrRegisterContainerNotFound)
	}

	rootName := j.root.GetRootContainerName()

	upgradeReq := &velez_api.UpgradeSmerd_Request{
		Name:        rootName,
		Image:       info.Config.Image,
		Environment: j.req.GetEnvironment(),
	}

	extraLabels := sidecarLabels(j.req.GetServiceName())

	extraLabels[labels.OnboardedFromLabel] = info.ID

	stampElevatedAccessAllowance(extraLabels, j.req.GetIsElevatedAccessAllowed(), j.isCluster)

	payload := &velez_api.UpgradeSmerdTaskPayload{
		UpgradeRequest: upgradeReq,
		ExtraLabels:    extraLabels,
		RemovedLabels:  []string{labels.DisplayNameLabel},

		IsSidecarsSkipped:  true,
		IsOldContainerKept: true,
	}

	rootOverride := rootUpgradeRequest{
		serviceName: j.req.GetServiceName(),
		containerID: j.root.GetRootContainerId(),
		ports:       j.req.GetPorts(),
		keepPorts:   !replaceRootPortsOf(j.req),
		links:       linksForContainer(j.req.GetBindMountLinks(), j.root.GetRootContainerId(), false),
	}

	err = applyRegisterOverrides(payload, info, rootOverride)
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = j.upgradeAndWait(ctx, rootName, payload)
	if err != nil {
		return rerrors.Wrap(err)
	}

	created, found, err := runtime.Inspect(ctx, rootName)
	if err != nil {
		return rerrors.Wrap(err, "error inspecting recreated network root")
	}

	if !found || created.HostConfig == nil {
		return rerrors.Wrap(user_errors.ErrRegisterContainerNotFound)
	}

	err = attachMovedNetworks(ctx, runtime, created.ID, info, created.HostConfig.NetworkMode)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}
