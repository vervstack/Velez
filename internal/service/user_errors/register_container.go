package user_errors

import (
	"go.redsock.ru/rerrors"
	"google.golang.org/grpc/codes"
)

var (
	// ErrRegisterContainerNotFound is returned by register_container's
	// inspect_container when the container id resolves to no container.
	ErrRegisterContainerNotFound = rerrors.New("container to register not found", codes.NotFound)

	// ErrContainerAlreadyLinked is returned by register_container's
	// inspect_container when the container already carries a service label
	// or has a binding.
	ErrContainerAlreadyLinked = rerrors.New("container is already linked to a service", codes.AlreadyExists)

	// ErrContainerIsSidecar is returned by register_container's
	// inspect_container for a Velez sidecar container.
	ErrContainerIsSidecar = rerrors.New("sidecar containers can't be registered", codes.FailedPrecondition)

	// ErrContainerIsVelez is returned by RegisterContainer for a container
	// running a Velez image.
	ErrContainerIsVelez = rerrors.New("Velez containers can't be registered", codes.FailedPrecondition)

	// ErrContainerSharesNetwork is returned by RegisterContainer for a
	// container that runs in another container's network namespace.
	ErrContainerSharesNetwork = rerrors.New(
		"container shares another container's network, register the network root instead",
		codes.FailedPrecondition,
	)

	ErrOnboardPreviewStale = rerrors.New(
		"onboarding preview changed; review it again", codes.FailedPrecondition,
	)
	ErrOnboardOptionsMissing = rerrors.New(
		"onboarding task predates descriptor options; onboard the container again", codes.FailedPrecondition,
	)

	ErrPreviewRequestMismatch = rerrors.New(
		"preview request does not match the registration request", codes.InvalidArgument,
	)

	// ErrPreviewRoleNotInGroup is returned by PreviewRegisterContainer when the
	// requested root or service container is not part of the onboarded group.
	ErrPreviewRoleNotInGroup = rerrors.New(
		"root and service containers must belong to the onboarded container group",
		codes.InvalidArgument,
	)

	// ErrRegisterServiceNotInGroup is returned by RegisterContainer when the
	// service container does not share the requested container's network.
	ErrRegisterServiceNotInGroup = rerrors.New(
		"service container must share the network of the requested container",
		codes.InvalidArgument,
	)

	// ErrRegisterServiceContainerUnsupported is returned by RegisterContainer
	// for a service container other than the network root combined with a
	// non-generic pattern or recreate settings.
	ErrRegisterServiceContainerUnsupported = rerrors.New(
		"a service container other than the network root supports generic, couchdb or postgres patterns "+
			"with ports kept on the network root (no port overrides, runner/registry patterns or single-node volume links)",
		codes.InvalidArgument,
	)

	// ErrRegisterRootNotInGroup is returned by RegisterContainer when the requested new root does not share the
	// requested container's network.
	ErrRegisterRootNotInGroup = rerrors.New(
		"root container must share the network of the requested container",
		codes.InvalidArgument,
	)

	// ErrRegisterRootSwitchUnsupported is returned by RegisterContainer for a network root switch combined with a
	// non-generic pattern or recreate settings.
	ErrRegisterRootSwitchUnsupported = rerrors.New(
		"switching the network root supports generic, couchdb or postgres patterns "+
			"with ports kept on the network root (no port overrides, runner/registry patterns or single-node volume links)",
		codes.InvalidArgument,
	)

	// ErrSidecarLeftoverExists is returned by recreate_sidecars when a
	// previous attempt left a "<name>_old" container next to a live sidecar.
	ErrSidecarLeftoverExists = rerrors.New("sidecar backup container already exists", codes.FailedPrecondition)

	// ErrObservedContainersUnavailable is returned by register_container when
	// the live storage backend exposes no observed container storage.
	ErrObservedContainersUnavailable = rerrors.New("observed containers storage is unavailable", codes.FailedPrecondition)

	// ErrRegisterContainerIdRequired is returned by RegisterContainer for an
	// empty container id.
	ErrRegisterContainerIdRequired = rerrors.New("container id is required", codes.InvalidArgument)

	// ErrRegisterServiceNameRequired is returned by RegisterContainer for an
	// empty service name.
	ErrRegisterServiceNameRequired = rerrors.New("service name is required", codes.InvalidArgument)

	// ErrBindMountNotLinked is returned by register_container's
	// inspect_container when the container has a bind mount that is not
	// listed in the request's bind mount links. The wrap message lists the
	// offending source -> target pairs.
	ErrBindMountNotLinked = rerrors.New("bind mounts are not linked", codes.FailedPrecondition)

	// ErrBindMountLinkUnknown is returned by register_container's
	// inspect_container for a bind mount link whose source is not a bind
	// mount of the container.
	ErrBindMountLinkUnknown = rerrors.New("bind mount link matches no bind mount of the container", codes.InvalidArgument)

	// ErrBindMountSystemPathLinked is returned by register_container's
	// inspect_container for a bind mount link, not kept as a bind, whose
	// source is a system path (device, socket, /proc, /sys, /run). The wrap
	// message names the source.
	ErrBindMountSystemPathLinked = rerrors.New(
		"system path cannot be linked to a volume, keep it as a bind mount", codes.InvalidArgument)

	// ErrBindMountKeptWithVolumeName is returned by register_container's
	// inspect_container for a bind mount link that is kept as a bind and also
	// names a volume. The wrap message names the source.
	ErrBindMountKeptWithVolumeName = rerrors.New(
		"a bind mount kept as a bind cannot have a volume name", codes.InvalidArgument)

	// ErrRegisterPortsWithKeepMapping is returned by RegisterContainer when
	// ports are given together with keep_port_mapping.
	ErrRegisterPortsWithKeepMapping = rerrors.New(
		"ports can't be set together with keep_port_mapping", codes.InvalidArgument)

	// ErrVolumeOptionsConflict is returned when a volume to create already
	// exists with a different driver or options.
	ErrVolumeOptionsConflict = rerrors.New("volume already exists with different options", codes.AlreadyExists)

	// ErrPgCredentialsRequired is returned by register_container's
	// verify_pg_login when neither the container env nor the request carries
	// the Postgres superuser and password.
	ErrPgCredentialsRequired = rerrors.New(
		"postgres superuser and password are required: the container env has none", codes.InvalidArgument)

	// ErrPgLoginFailed is returned by register_container's verify_pg_login
	// when a real login with the resolved credentials fails. It wraps the
	// driver error.
	ErrPgLoginFailed = rerrors.New("postgres login with the given credentials failed", codes.FailedPrecondition)

	// ErrRunnerTargetRequired is returned by RegisterContainer for a runner
	// pattern without a target.
	ErrRunnerTargetRequired = rerrors.New("runner target is required", codes.InvalidArgument)

	// ErrRegistryCredentialsRequired is returned by RegisterContainer for a
	// registry pattern carrying only one of username and password, and by
	// register_container's verify_registry_login when the container is
	// configured with htpasswd auth but the request carries no login.
	ErrRegistryCredentialsRequired = rerrors.New(
		"registry username and password are required: the container is configured with htpasswd auth",
		codes.InvalidArgument)

	// ErrRegistryLoginFailed is returned by register_container's
	// verify_registry_login when a real login against the registry with the
	// given credentials does not succeed.
	ErrRegistryLoginFailed = rerrors.New("registry login with the given credentials failed", codes.FailedPrecondition)
)
