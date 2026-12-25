package jobs

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/clients/node_clients/docker/dockerutils/parser"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

const (
	stepLinkBindMounts = "link_bind_mounts"

	localVolumeDriver = "local"
)

var invalidVolumeNameChars = regexp.MustCompile(`[^a-zA-Z0-9_.-]+`)

type bindMountLink = velez_api.RegisterContainer_Request_BindMountLink

// linkedBindMount is a bind mount of the registered container replaced by a
// named volume backed by the same host directory.
type linkedBindMount struct {
	source     string
	target     string
	volumeName string
}

// deriveLinkedVolumeName builds "<service>_<target path>" with every
// character Docker rejects in a volume name collapsed to "_".
func deriveLinkedVolumeName(serviceName, target string) string {
	raw := serviceName + "_" + strings.Trim(target, "/")

	return invalidVolumeNameChars.ReplaceAllString(raw, "_")
}

// bindMountPlan is how every bind mount of the registered container is
// recreated: replaced by a named volume (linked) or left as a bind (kept).
type bindMountPlan struct {
	linked []linkedBindMount
	kept   []*velez_api.BindMount
}

// resolveBindMountLinks pairs every bind mount of the container with its
// link. A bind mount without a link, a link matching no bind mount, a system
// path linked to a volume, or a kept bind mount with a volume name is refused.
func resolveBindMountLinks(
	serviceName string, mounts []container.MountPoint, links []*bindMountLink,
) (bindMountPlan, error) {
	linksBySource := make(map[string]*bindMountLink, len(links))
	for _, link := range links {
		linksBySource[link.GetSource()] = link
	}

	linked := make([]linkedBindMount, 0, len(links))
	keptMounts := make([]container.MountPoint, 0)
	unlinked := make([]string, 0)
	matched := make(map[string]struct{}, len(links))

	for _, m := range mounts {
		if m.Type != mount.TypeBind {
			continue
		}

		link, isLinked := linksBySource[m.Source]
		if !isLinked {
			unlinked = append(unlinked, m.Source+" -> "+m.Destination)

			continue
		}

		matched[m.Source] = struct{}{}

		if link.GetIsKeptAsBind() {
			if link.GetVolumeName() != "" {
				return bindMountPlan{}, rerrors.Wrap(user_errors.ErrBindMountKeptWithVolumeName, m.Source)
			}

			keptMounts = append(keptMounts, m)

			continue
		}

		if isSystemPath(m.Source) {
			return bindMountPlan{}, rerrors.Wrap(user_errors.ErrBindMountSystemPathLinked, m.Source)
		}

		volumeName := link.GetVolumeName()
		if volumeName == "" {
			volumeName = deriveLinkedVolumeName(serviceName, m.Destination)
		}

		linked = append(linked, linkedBindMount{
			source:     m.Source,
			target:     m.Destination,
			volumeName: volumeName,
		})
	}

	if len(unlinked) != 0 {
		return bindMountPlan{}, rerrors.Wrap(user_errors.ErrBindMountNotLinked, strings.Join(unlinked, ", "))
	}

	unknown := make([]string, 0)

	for _, link := range links {
		_, isMatched := matched[link.GetSource()]
		if !isMatched {
			unknown = append(unknown, link.GetSource())
		}
	}

	if len(unknown) != 0 {
		return bindMountPlan{}, rerrors.Wrap(user_errors.ErrBindMountLinkUnknown, strings.Join(unknown, ", "))
	}

	plan := bindMountPlan{
		linked: linked,
		kept:   parser.ToBindMount(keptMounts),
	}

	return plan, nil
}

func linkedVolumes(linked []linkedBindMount) []*velez_api.Volume {
	out := make([]*velez_api.Volume, 0, len(linked))

	for _, l := range linked {
		out = append(out, &velez_api.Volume{
			VolumeName:    l.volumeName,
			ContainerPath: l.target,
		})
	}

	return out
}

func bindVolumeRequest(l linkedBindMount) container_runtime.EnsureVolumeRequest {
	return container_runtime.EnsureVolumeRequest{
		Name:   l.volumeName,
		Driver: localVolumeDriver,
		DriverOpts: map[string]string{
			"type":   "none",
			"o":      "bind",
			"device": l.source,
		},
	}
}

// registerVolumes are the volumes the registered container is recreated with:
// its named volumes plus the linked bind mounts.
func registerVolumes(info container.InspectResponse, linked []linkedBindMount) []*velez_api.Volume {
	volumes := parser.ToVolumesFromInspect(info)

	return append(volumes, linkedVolumes(linked)...)
}

type registerUpgradeAccessor interface {
	GetServiceName() string
	GetKeepPortMapping() bool
	GetPorts() []*velez_api.Port
	GetBindMountLinks() []*bindMountLink
}

// applyRegisterOverrides sets the ports, volumes and stop-first behaviour the
// recreate upgrade needs. Ports are always overridden (empty means none) since
// the request states them explicitly; volumes only when bind mounts are linked.
func applyRegisterOverrides(
	payload *velez_api.UpgradeSmerdTaskPayload, info container.InspectResponse, req registerUpgradeAccessor,
) error {
	ports := req.GetPorts()
	if req.GetKeepPortMapping() {
		ports = parser.ToPortsFromInspect(info)
	}

	payload.StopOldFirst = isStopOldFirstRequired(info, ports, req.GetKeepPortMapping())

	payload.PortsOverride = &velez_api.UpgradeSmerdTaskPayload_PortsOverride{Ports: ports}

	links := req.GetBindMountLinks()
	if withID, ok := req.(interface{ GetContainerId() string }); ok {
		links = linksForContainer(links, withID.GetContainerId(), true)
	}

	if len(links) == 0 {
		return nil
	}

	plan, err := resolveBindMountLinks(req.GetServiceName(), info.Mounts, links)
	if err != nil {
		return rerrors.Wrap(err)
	}

	payload.VolumesOverride = &velez_api.UpgradeSmerdTaskPayload_VolumesOverride{
		Volumes:    registerVolumes(info, plan.linked),
		BindMounts: plan.kept,
	}

	return nil
}

// linkBindMountsJob creates the named volumes that replace the container's
// bind mounts, before the container is touched.
type linkBindMountsJob struct {
	runtimes container_runtime.RuntimeResolver

	req registerRequestAccessor
}

func (j *linkBindMountsJob) Do(ctx context.Context) error {
	if len(j.req.GetBindMountLinks()) == 0 {
		return nil
	}

	runtime, err := j.runtimes.Runtime(ctx, j.req.GetEnvironment())
	if err != nil {
		return rerrors.Wrap(err, "error resolving container runtime")
	}

	byTarget := make(map[string][]*bindMountLink)

	for _, link := range j.req.GetBindMountLinks() {
		target := link.GetContainerId()
		if target == "" {
			target = j.req.GetContainerId()
		}

		byTarget[target] = append(byTarget[target], link)
	}

	targets := make([]string, 0, len(byTarget))
	for target := range byTarget {
		targets = append(targets, target)
	}

	sort.Strings(targets)

	for _, target := range targets {
		err = j.ensureTargetVolumes(ctx, runtime, target, byTarget[target])
		if err != nil {
			return rerrors.Wrap(err)
		}
	}

	return nil
}

func (j *linkBindMountsJob) ensureTargetVolumes(
	ctx context.Context, runtime container_runtime.ContainerRuntime, target string, links []*bindMountLink,
) error {
	info, found, err := runtime.InspectAny(ctx, target)
	if err != nil {
		return rerrors.Wrap(err, "error inspecting link target container")
	}

	if !found {
		return rerrors.Wrap(user_errors.ErrRegisterContainerNotFound, target)
	}

	plan, err := resolveBindMountLinks(j.req.GetServiceName(), info.Mounts, links)
	if err != nil {
		return rerrors.Wrap(err)
	}

	for _, l := range plan.linked {
		err = runtime.EnsureVolume(ctx, bindVolumeRequest(l))
		if err != nil {
			return rerrors.Wrap(err, fmt.Sprintf("error creating volume %q", l.volumeName))
		}
	}

	return nil
}

func linksForContainer(links []*bindMountLink, targetID string, includeUntagged bool) []*bindMountLink {
	out := make([]*bindMountLink, 0, len(links))

	for _, link := range links {
		if link.GetContainerId() == targetID || (includeUntagged && link.GetContainerId() == "") {
			out = append(out, link)
		}
	}

	return out
}

// rewriteBindsForLinks replaces the host source of linked bind specs with their named volume, keeping
// destination and mode suffixes. No links means binds stay untouched.
func rewriteBindsForLinks(
	binds []string, mounts []container.MountPoint, serviceName string, links []*bindMountLink,
) ([]string, error) {
	if len(links) == 0 {
		return binds, nil
	}

	plan, err := resolveBindMountLinks(serviceName, mounts, links)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	volumeBySource := make(map[string]string, len(plan.linked))
	for _, l := range plan.linked {
		volumeBySource[l.source] = l.volumeName
	}

	out := make([]string, len(binds))
	copy(out, binds)

	for i, spec := range binds {
		source, _, hasColon := strings.Cut(spec, ":")
		if !hasColon {
			continue
		}

		if volume, found := volumeBySource[source]; found {
			out[i] = volume + strings.TrimPrefix(spec, source)
		}
	}

	return out, nil
}
