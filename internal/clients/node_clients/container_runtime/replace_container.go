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

// ReversibleContainerReplacer changes ownership labels through the same
// rollback-capable replacement used by other onboarding flows.
type ReversibleContainerReplacer interface {
	AdoptContainer(
		ctx context.Context, source container.InspectResponse, targetLabels map[string]string,
		extraEnv []string, initialize func(containerId string) error,
	) error
	DetachAdoptedContainer(
		ctx context.Context, source container.InspectResponse, initialize func(containerId string) error,
	) error
}

type ContainerMountReplacer interface {
	ReplaceContainerMounts(ctx context.Context, source container.InspectResponse, extraMounts []mount.Mount) error
}

type replacementOptions struct {
	extraMounts []mount.Mount
	originalId  string
	extraEnv    []string
	initialize  func(containerId string) error
	detached    *detachedImageConfig

	// keepWritableLayer commits the stopped source into a snapshot image and
	// recreates the container from it, preserving unmounted filesystem
	// changes. Onboarding flows need it; plain mount replacement must not
	// touch the image reference.
	keepWritableLayer bool
	// removeBackups drops the renamed source containers once the replacement
	// succeeds. Flows that keep the source as a restoration target set false.
	removeBackups bool
	// lenientBackupRemove logs backup-removal failures instead of failing:
	// onboarding keeps a leftover backup rather than breaking the flow.
	lenientBackupRemove bool
}

const (
	OnboardingSnapshotLabel = "velez.onboarding.snapshot"

	startReplacementMaxAttempts = 5
	startReplacementRetryDelay  = 200 * time.Millisecond
	portAlreadyInUseError       = "address already in use"
)

type containerSwap struct {
	extraMounts []mount.Mount
	source      container.InspectResponse
	name        string
	replacement string
	isRenamed   bool
	original    *container.InspectResponse
	snapshot    string
	extraEnv    []string
	detached    *detachedImageConfig
}

func (r *dockerRuntime) ReplaceContainerMounts(
	ctx context.Context, source container.InspectResponse, extraMounts []mount.Mount,
) error {
	targetLabels := maps.Clone(source.Config.Labels)
	opts := replacementOptions{extraMounts: extraMounts, removeBackups: true}

	return r.replaceContainerLabels(ctx, source, targetLabels, opts)
}

func (r *dockerRuntime) ReplaceContainerLabels(
	ctx context.Context, source container.InspectResponse, targetLabels map[string]string, originalId string,
) error {
	// Adoption (originalId == "") keeps the renamed source as a restore
	// target; restore (originalId set) drops the adopted container.
	opts := replacementOptions{originalId: originalId, removeBackups: originalId != ""}

	return r.replaceContainerLabels(ctx, source, targetLabels, opts)
}

func (r *dockerRuntime) ReplaceForOnboarding(
	ctx context.Context, source container.InspectResponse, targetLabels map[string]string,
	initialize func(containerId string) error,
) error {
	opts := replacementOptions{
		initialize: initialize, keepWritableLayer: true,
		removeBackups: true, lenientBackupRemove: true,
	}

	return r.replaceContainerLabels(ctx, source, targetLabels, opts)
}

func (r *dockerRuntime) AdoptContainer(
	ctx context.Context, source container.InspectResponse, targetLabels map[string]string,
	extraEnv []string, initialize func(containerId string) error,
) error {
	opts := replacementOptions{
		extraEnv: extraEnv, initialize: initialize, keepWritableLayer: true,
		removeBackups: true, lenientBackupRemove: true,
	}

	return r.replaceContainerLabels(ctx, source, targetLabels, opts)
}

func (r *dockerRuntime) DetachAdoptedContainer(
	ctx context.Context, source container.InspectResponse, initialize func(containerId string) error,
) error {
	baseImage, err := r.cli.ImageInspect(ctx, source.Config.Labels[OnboardingSnapshotLabel])
	if err != nil || baseImage.Config == nil {
		return rerrors.Wrap(user_errors.ErrGaragePreservation)
	}

	detached := detachedImageConfig{
		reference: detachedImageReference(source.Name),
		platform:  detachedImagePlatform(baseImage),
		env:       baseImage.Config.Env,
	}

	opts := replacementOptions{
		initialize: initialize, detached: &detached,
		keepWritableLayer: true, removeBackups: true, lenientBackupRemove: true,
	}

	err = r.replaceContainerLabels(ctx, source, baseImage.Config.Labels, opts)
	if err != nil {
		return rerrors.Wrap(err)
	}

	_, err = r.cli.ImageRemove(ctx, baseImage.ID, image.RemoveOptions{})
	if err != nil {
		log.Warn().Err(err).Msg("could not remove Garage onboarding snapshot")
	}

	return nil
}

func (r *dockerRuntime) replaceContainerLabels(
	ctx context.Context, source container.InspectResponse, targetLabels map[string]string, opts replacementOptions,
) error {
	originalId := opts.originalId
	initialize := opts.initialize

	// isManaged: the replacement stays under Velez management (adoption or
	// onboarding). Restore (originalId set) and detach return the container to
	// its pre-onboarding, unmanaged state, so neither stamps Velez labels.
	isManaged := originalId == "" && opts.detached == nil

	if isManaged {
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

	root.extraEnv = opts.extraEnv
	root.extraMounts = opts.extraMounts
	root.detached = opts.detached

	if originalId != "" {
		original, found, inspectErr := r.InspectAny(ctx, originalId)
		if inspectErr != nil {
			return rerrors.Wrap(inspectErr)
		}

		if !found {
			return user_errors.New("the original WebServer container is unavailable to restore: backup not found")
		}

		if original.Name != "/"+backupContainerName(originalId) {
			msg := "the original WebServer container is unavailable to restore: unexpected name " + original.Name

			return user_errors.New(msg)
		}

		if original.State.Running {
			return user_errors.New("the original WebServer container is unavailable to restore: backup is still running")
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

	err = r.replaceNetworkGroup(ctx, swaps, sharers, targetLabels, opts.keepWritableLayer, isManaged)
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
	if !opts.removeBackups {
		cleanup = swaps[1:]
	}

	return r.removeSwapBackups(ctx, cleanup, opts.lenientBackupRemove)
}

func (r *dockerRuntime) removeSwapBackups(ctx context.Context, swaps []*containerSwap, lenient bool) error {
	var err error

	for _, swap := range slices.Backward(swaps) {
		removeErr := r.cli.ContainerRemove(ctx, swap.source.ID, container.RemoveOptions{})
		if lenient && removeErr != nil {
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
	keepWritableLayer bool, isManaged bool,
) error {
	root := swaps[0]

	err := r.swapContainer(ctx, root, targetLabels, root.source.HostConfig.NetworkMode, keepWritableLayer)
	if err != nil {
		return rerrors.Wrap(err)
	}

	for _, swap := range swaps[1:] {
		mode := container.NetworkMode("container:" + root.replacement)

		// Sharers are recreated from their own source config, whose labels may
		// predate environment scoping - stamp them like the root's instead of
		// copying verbatim, so the replacement stays visible to this
		// environment's label-scoped listing.
		sharerLabels := swap.source.Config.Labels
		if isManaged {
			sharerLabels = maps.Clone(sharerLabels)
			if sharerLabels == nil {
				sharerLabels = make(map[string]string)
			}

			sharerLabels[labels.CreatedWithVelezLabel] = labelValueTrue
			r.resolver.StampLabels(sharerLabels)
		}

		err = r.swapContainer(ctx, swap, sharerLabels, mode, keepWritableLayer)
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

	recreate := PrepareRecreate(source, func(config *container.Config, host *container.HostConfig) {
		config.Labels = targetLabels
		if len(swap.extraEnv) != 0 {
			config.Env = append(slices.Clone(config.Env), swap.extraEnv...)
		}

		host.NetworkMode = mode
	}, func(host *container.HostConfig) {
		host.Mounts = append(host.Mounts, swap.extraMounts...)
	})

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

	err = r.prepareSwapImage(ctx, swap, &recreate.Config, keepWritableLayer)
	if err != nil {
		return rerrors.Wrap(err)
	}

	created, err := recreate.Create(ctx, r.cli, swap.name)
	if err != nil {
		return fmt.Errorf("recreate %s: %w", swap.name, err)
	}

	swap.replacement = created.ID
	if source.State.Running {
		err = r.startReplacement(ctx, created.ID, swap.name)
		if err != nil {
			return rerrors.Wrap(err)
		}
	}

	return nil
}

// startReplacement starts the swapped-in container, retrying briefly when the
// bind of the host port the source just released fails: ContainerStop returns
// before the userland proxy holding the port is reaped, so the same port can
// be transiently unavailable right after the stop.
func (r *dockerRuntime) startReplacement(ctx context.Context, id, name string) error {
	var err error

	for range startReplacementMaxAttempts {
		err = r.cli.ContainerStart(ctx, id, container.StartOptions{})
		if err == nil {
			return nil
		}

		if !strings.Contains(err.Error(), portAlreadyInUseError) {
			break
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("start replacement for %s: %w", name, err)
		case <-time.After(startReplacementRetryDelay):
		}
	}

	return fmt.Errorf("start replacement for %s: %w", name, err)
}

func (r *dockerRuntime) prepareSwapImage(
	ctx context.Context, swap *containerSwap, config *container.Config, keepWritableLayer bool,
) error {
	if swap.detached != nil {
		swap.snapshot = swap.detached.reference

		err := r.importDetachedContainer(ctx, swap.source.ID, *swap.detached)
		if err != nil {
			return rerrors.Wrap(err)
		}

		config.Image = swap.detached.reference
		config.Env = swap.detached.env

		return nil
	}

	if !keepWritableLayer {
		return nil
	}

	// Commit after stopping the process so unmounted config is copied
	// consistently. Resolved mounts still point to the original data.
	snapshot, err := r.cli.ContainerCommit(ctx, swap.source.ID, container.CommitOptions{})
	if err != nil {
		return fmt.Errorf("snapshot %s for replacement: %w", swap.name, err)
	}

	swap.snapshot = snapshot.ID
	config.Image = snapshot.ID
	config.Labels = maps.Clone(config.Labels)

	if config.Labels == nil {
		config.Labels = make(map[string]string, 1)
	}

	if len(swap.extraMounts) == 0 || config.Labels[OnboardingSnapshotLabel] == "" {
		config.Labels[OnboardingSnapshotLabel] = snapshot.ID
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
