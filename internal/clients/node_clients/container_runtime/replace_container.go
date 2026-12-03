package container_runtime

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/api/types/mount"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/go-connections/nat"
	"github.com/rs/zerolog/log"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/clients/node_clients/runtime_policy"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

// ContainerLabelReplacer is used by onboarding to change immutable Docker labels.
type ContainerLabelReplacer interface {
	ReplaceContainerLabels(
		ctx context.Context, source container.InspectResponse, targetLabels map[string]string, originalId string,
	) error
}

// OnboardingContainerReplacer keeps the original available until initialization succeeds.
type OnboardingContainerReplacer interface {
	ReplaceForOnboarding(
		ctx context.Context, source container.InspectResponse, targetLabels map[string]string,
		initialize func(containerId string) error,
	) error
}

const (
	OnboardingSnapshotLabel = "velez.onboarding.snapshot"
)

type containerSwap struct {
	source      container.InspectResponse
	name        string
	replacement string
	isRenamed   bool
	original    *container.InspectResponse
	snapshot    string
}

func (r *dockerRuntime) ReplaceContainerLabels(
	ctx context.Context, source container.InspectResponse, targetLabels map[string]string, originalId string,
) error {
	return r.replaceContainerLabels(ctx, source, targetLabels, originalId, nil)
}

func (r *dockerRuntime) ReplaceForOnboarding(
	ctx context.Context, source container.InspectResponse, targetLabels map[string]string,
	initialize func(containerId string) error,
) error {
	return r.replaceContainerLabels(ctx, source, targetLabels, "", initialize)
}

func (r *dockerRuntime) replaceContainerLabels(
	ctx context.Context, source container.InspectResponse, targetLabels map[string]string, originalId string,
	initialize func(containerId string) error,
) error {
	if originalId == "" {
		targetLabels[labels.CreatedWithVelezLabel] = labelValueTrue
		r.resolver.StampLabels(targetLabels)

		policyConfig := *source.HostConfig

		err := runtime_policy.Resolve(ctx, r.settings, &policyConfig, source.Config.Image, targetLabels)
		if err != nil {
			return rerrors.Wrap(err)
		}
	}

	sharers, err := r.networkSharers(ctx, source)
	if err != nil {
		return rerrors.Wrap(err)
	}

	root := newContainerSwap(source)

	if originalId != "" {
		original, found, inspectErr := r.InspectAny(ctx, originalId)
		if inspectErr != nil {
			return rerrors.Wrap(inspectErr)
		}

		if !found || original.Name != "/"+backupContainerName(originalId) || original.State.Running {
			return user_errors.New("the original WebServer container is unavailable to restore")
		}

		root.original = &original
	}

	swaps := []*containerSwap{root}
	for _, sharer := range sharers {
		if sharer.HostConfig.NetworkMode.ConnectedContainer() != swaps[0].name {
			swaps = append(swaps, newContainerSwap(sharer))
		}
	}

	for _, swap := range swaps {
		if swap.source.HostConfig.AutoRemove {
			return user_errors.New("cannot replace an auto-remove container: " + swap.name)
		}
	}

	err = r.replaceNetworkGroup(ctx, swaps, sharers, targetLabels, initialize != nil)
	if err == nil && initialize != nil {
		err = initialize(root.replacement)
	}

	if err != nil {
		restoreErr := r.rollbackContainerSwaps(ctx, swaps, sharers)
		if restoreErr != nil && initialize != nil {
			log.Error().Err(restoreErr).Str("container", source.ID).Msg("could not restore onboarding backup")
		}

		return errors.Join(err, restoreErr)
	}

	cleanup := swaps
	if originalId == "" && initialize == nil {
		cleanup = swaps[1:]
	}

	return r.removeSwapBackups(ctx, cleanup, initialize != nil)
}

func (r *dockerRuntime) removeSwapBackups(ctx context.Context, swaps []*containerSwap, isOnboarding bool) error {
	var err error

	for _, swap := range slices.Backward(swaps) {
		removeErr := r.cli.ContainerRemove(ctx, swap.source.ID, container.RemoveOptions{})
		if isOnboarding && removeErr != nil {
			log.Warn().Err(removeErr).Str("container", swap.source.ID).Msg("could not remove onboarding backup")

			continue
		}

		if removeErr != nil {
			err = errors.Join(err, fmt.Errorf("remove backup for %s: %w", swap.name, removeErr))
		}
	}

	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func (r *dockerRuntime) rollbackContainerSwaps(
	ctx context.Context, swaps []*containerSwap, sharers []container.InspectResponse,
) error {
	recoveryCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
	defer cancel()

	err := r.restoreNetworkGroup(recoveryCtx, swaps, sharers)

	for _, swap := range swaps {
		if swap.snapshot == "" {
			continue
		}

		_, removeErr := r.cli.ImageRemove(recoveryCtx, swap.snapshot, image.RemoveOptions{})

		err = errors.Join(err, removeErr)
	}

	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func backupContainerName(id string) string {
	return "velez-backup-" + id
}

func newContainerSwap(source container.InspectResponse) *containerSwap {
	return &containerSwap{source: source, name: strings.TrimPrefix(source.Name, "/")}
}

func (r *dockerRuntime) networkSharers(
	ctx context.Context, root container.InspectResponse,
) ([]container.InspectResponse, error) {
	list, err := r.ListAllContainers(ctx, 0)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	var sharers []container.InspectResponse

	for _, summary := range list {
		if summary.ID == root.ID || !strings.HasPrefix(summary.HostConfig.NetworkMode, "container:") {
			continue
		}

		member, found, inspectErr := r.InspectAny(ctx, summary.ID)
		if inspectErr != nil {
			return nil, rerrors.Wrap(inspectErr)
		}

		if !found || member.HostConfig == nil || !member.HostConfig.NetworkMode.IsContainer() {
			continue
		}

		ref := member.HostConfig.NetworkMode.ConnectedContainer()
		if ref != "" && (ref == strings.TrimPrefix(root.Name, "/") || strings.HasPrefix(root.ID, ref)) {
			sharers = append(sharers, member)
		}
	}

	return sharers, nil
}

func (r *dockerRuntime) replaceNetworkGroup(
	ctx context.Context, swaps []*containerSwap, sharers []container.InspectResponse, targetLabels map[string]string,
	keepWritableLayer bool,
) error {
	root := swaps[0]

	err := r.swapContainer(ctx, root, targetLabels, root.source.HostConfig.NetworkMode, keepWritableLayer)
	if err != nil {
		return rerrors.Wrap(err)
	}

	for _, swap := range swaps[1:] {
		mode := container.NetworkMode("container:" + root.replacement)

		err = r.swapContainer(ctx, swap, swap.source.Config.Labels, mode, keepWritableLayer)
		if err != nil {
			return rerrors.Wrap(err)
		}
	}

	return r.restartNameSharers(ctx, root.name, sharers)
}

func (r *dockerRuntime) restartNameSharers(
	ctx context.Context, rootName string, sharers []container.InspectResponse,
) error {
	var err error

	for _, member := range sharers {
		if member.HostConfig.NetworkMode.ConnectedContainer() != rootName || !member.State.Running {
			continue
		}

		restartErr := r.cli.ContainerRestart(ctx, member.ID, container.StopOptions{})
		if restartErr != nil {
			err = errors.Join(err, fmt.Errorf("restart network sharer %s: %w", member.Name, restartErr))
		}
	}

	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func (r *dockerRuntime) swapContainer(
	ctx context.Context, swap *containerSwap, targetLabels map[string]string, mode container.NetworkMode,
	keepWritableLayer bool,
) error {
	source := swap.source
	if source.State.Restarting || source.State.Paused {
		return user_errors.New("container is paused or restarting: " + swap.name)
	}

	config := *source.Config

	config.Labels = targetLabels

	hostConfig := *source.HostConfig

	hostConfig.NetworkMode = mode

	if mode.IsContainer() {
		config.Hostname = ""
		config.Domainname = ""
		config.ExposedPorts = nil
		hostConfig.PortBindings = nil
		hostConfig.PublishAllPorts = false
	}

	preserveResolvedMounts(&hostConfig, source.Mounts)

	endpoints := replacementEndpoints(source)
	if source.State.Running && !mode.IsContainer() && source.NetworkSettings != nil {
		hostConfig.PortBindings = maps.Clone(hostConfig.PortBindings)
		if hostConfig.PortBindings == nil {
			hostConfig.PortBindings = make(nat.PortMap)
		}

		for port, bindings := range source.NetworkSettings.Ports {
			if len(bindings) > 0 {
				hostConfig.PortBindings[port] = bindings
			}
		}
	}

	err := r.cli.ContainerRename(ctx, source.ID, backupContainerName(source.ID))
	if err != nil {
		return fmt.Errorf("rename %s for replacement: %w", swap.name, err)
	}

	swap.isRenamed = true

	if source.State.Running {
		err = r.cli.ContainerStop(ctx, source.ID, container.StopOptions{})
		if err != nil {
			return fmt.Errorf("stop %s for replacement: %w", swap.name, err)
		}
	}

	if swap.original != nil {
		return r.startOriginal(ctx, swap)
	}

	if keepWritableLayer {
		// Commit after stopping the process so unmounted databases and config are
		// copied consistently. The resolved mounts still point to the original data.
		snapshot, commitErr := r.cli.ContainerCommit(ctx, source.ID, container.CommitOptions{})
		if commitErr != nil {
			return fmt.Errorf("snapshot %s for replacement: %w", swap.name, commitErr)
		}

		swap.snapshot = snapshot.ID
		config.Image = snapshot.ID
		config.Labels = make(map[string]string, len(targetLabels)+1)

		maps.Copy(config.Labels, targetLabels)

		config.Labels[OnboardingSnapshotLabel] = snapshot.ID
	}

	created, err := r.cli.ContainerCreate(ctx, &config, &hostConfig, endpoints, nil, swap.name)
	if err != nil {
		return fmt.Errorf("recreate %s: %w", swap.name, err)
	}

	swap.replacement = created.ID
	if source.State.Running {
		err = r.cli.ContainerStart(ctx, created.ID, container.StartOptions{})
		if err != nil {
			return fmt.Errorf("start replacement for %s: %w", swap.name, err)
		}
	}

	return nil
}

func (r *dockerRuntime) startOriginal(ctx context.Context, swap *containerSwap) error {
	id := swap.original.ID

	err := r.cli.ContainerRename(ctx, id, swap.name)
	if err != nil {
		return fmt.Errorf("restore original name of %s: %w", swap.name, err)
	}

	swap.replacement = id

	err = r.cli.ContainerStart(ctx, id, container.StartOptions{})
	if err != nil {
		return fmt.Errorf("start original %s: %w", swap.name, err)
	}

	return nil
}

func (r *dockerRuntime) restoreNetworkGroup(
	ctx context.Context, swaps []*containerSwap, sharers []container.InspectResponse,
) error {
	var err error

	for _, swap := range slices.Backward(swaps) {
		if swap.replacement == "" {
			continue
		}

		removeErr := r.undoReplacement(ctx, swap)
		if removeErr != nil {
			err = errors.Join(err, fmt.Errorf("remove replacement for %s: %w", swap.name, removeErr))
		}
	}

	for _, swap := range swaps {
		if !swap.isRenamed {
			continue
		}

		restoreErr := r.restoreContainer(ctx, swap)

		err = errors.Join(err, restoreErr)
	}

	if swaps[0].isRenamed {
		err = errors.Join(err, r.restartNameSharers(ctx, swaps[0].name, sharers))
	}

	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func (r *dockerRuntime) undoReplacement(ctx context.Context, swap *containerSwap) error {
	if swap.original == nil {
		opts := container.RemoveOptions{Force: true}

		err := r.cli.ContainerRemove(ctx, swap.replacement, opts)
		if err != nil {
			return rerrors.Wrap(err)
		}

		return nil
	}

	err := r.cli.ContainerStop(ctx, swap.replacement, container.StopOptions{})
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = r.cli.ContainerRename(ctx, swap.replacement, backupContainerName(swap.replacement))
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func (r *dockerRuntime) restoreContainer(ctx context.Context, swap *containerSwap) error {
	err := r.cli.ContainerRename(ctx, swap.source.ID, swap.name)
	if err != nil {
		return fmt.Errorf("restore name of %s: %w", swap.name, err)
	}

	if swap.source.State.Running {
		err = r.cli.ContainerStart(ctx, swap.source.ID, container.StartOptions{})
		if err != nil {
			return fmt.Errorf("restore %s: %w", swap.name, err)
		}
	}

	return nil
}

func replacementEndpoints(source container.InspectResponse) *network.NetworkingConfig {
	if source.NetworkSettings == nil || source.HostConfig.NetworkMode.IsContainer() {
		return nil
	}

	endpoints := make(map[string]*network.EndpointSettings, len(source.NetworkSettings.Networks))
	for name, current := range source.NetworkSettings.Networks {
		if current == nil {
			continue
		}

		endpoint := &network.EndpointSettings{
			IPAMConfig: current.IPAMConfig,
			Links:      current.Links,
			Aliases: slices.DeleteFunc(slices.Clone(current.Aliases), func(alias string) bool {
				return strings.HasPrefix(source.ID, alias)
			}),
			DriverOpts: maps.Clone(current.DriverOpts),
			GwPriority: current.GwPriority,
		}

		endpoints[name] = endpoint
	}

	return &network.NetworkingConfig{EndpointsConfig: endpoints}
}

func preserveResolvedMounts(host *container.HostConfig, mounts []container.MountPoint) {
	host.Mounts = slices.Clone(host.Mounts)
	host.Binds = slices.Clone(host.Binds)

	for _, point := range mounts {
		if point.Type != mount.TypeVolume {
			continue
		}

		if preserveExplicitMount(host, point) {
			continue
		}

		host.Mounts = append(host.Mounts, mount.Mount{
			Type: mount.TypeVolume, Source: point.Name, Target: point.Destination, ReadOnly: !point.RW,
		})
	}
}

func preserveExplicitMount(host *container.HostConfig, point container.MountPoint) bool {
	for i := range host.Mounts {
		if host.Mounts[i].Target == point.Destination {
			host.Mounts[i].Source = point.Name

			return true
		}
	}

	for i, bind := range host.Binds {
		parts := strings.Split(bind, ":")
		if parts[0] == point.Destination {
			host.Binds[i] = point.Name + ":" + bind

			return true
		}

		if len(parts) > 1 && parts[1] == point.Destination {
			return true
		}
	}

	return false
}
