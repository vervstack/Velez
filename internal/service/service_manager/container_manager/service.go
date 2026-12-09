package container_manager

import (
	"context"
	"time"

	"github.com/docker/docker/client"

	"go.vervstack.ru/Velez/internal/clients/node_clients"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/clients/node_clients/runtime_policy"
	"go.vervstack.ru/Velez/internal/storage"
)

// labelTrue is the value Velez writes for its boolean container labels.
const (
	labelTrue = "true"
)

// EnvironmentsProvider yields the currently-live environments storage. It's
// the container (not a snapshot) so a runtime swap from local_storage to
// postgres - cluster_clients.ClusterStateManagerContainer.Set - is picked up.
type EnvironmentsProvider interface {
	Environments() storage.EnvironmentsStorage
}

// ContainersProvider yields the currently-live observed containers storage.
type ContainersProvider interface {
	Containers() storage.ContainersStorage
	IsStatefull() bool
}

// JobsDrainer is the slice of the jobs engine SelfRedeploy needs. Declared
// locally: importing internal/jobs here would cycle through its real-infra
// test, which builds this package.
type JobsDrainer interface {
	BeginDrain()
	WaitForDrain(ctx context.Context) error
}

type ContainerServiceImpl struct {
	// dockerWrapper is now unused: DropSmerds (smerds_drop.go) was its last
	// remaining caller and has since migrated to the resolved
	// container_runtime.ContainerRuntime, same as ListSmerds/InspectSmerd
	// before it. Kept on the struct rather than removed per this repo's
	// backward-compatibility-first policy - flagged here rather than silently
	// deleted so a maintainer can decide whether to drop it in a follow-up.
	//nolint:unused // see comment above; intentionally kept, not deleted
	dockerWrapper node_clients.Docker
	dockerAPI     client.APIClient

	// runtimes resolves the ContainerRuntime serving a given environment - see
	// docs/container_runtimes. ListSmerds routes through it instead of calling
	// dockerWrapper.ListContainers directly (environment name -> suffix
	// resolution now lives in environments.Resolve, shared with
	// runtimes.Runtime, rather than being duplicated here).
	runtimes container_runtime.RuntimeResolver

	// bindings links containers to services in cluster mode; may be nil.
	containers ContainersProvider

	// settings yields the node settings holding the user image whitelist; may be nil.
	settings runtime_policy.SettingsProvider

	// jobsEngine drains in-flight tasks before the swapper takes over; nil in
	// tests that never self-redeploy.
	jobsEngine JobsDrainer
	// jobsDrainTimeout bounds the drain wait; non-positive skips the wait.
	jobsDrainTimeout time.Duration
	vervonomicons    storage.Storage
}

func (c *ContainerServiceImpl) SetVervonomiconStorage(store storage.Storage) {
	c.vervonomicons = store
}

func New(
	internalClients node_clients.NodeClients,
	runtimes container_runtime.RuntimeResolver,
	containers ContainersProvider,
	settings runtime_policy.SettingsProvider,
	jobsEngine JobsDrainer,
	jobsDrainTimeout time.Duration,
) *ContainerServiceImpl {
	return &ContainerServiceImpl{
		dockerAPI: internalClients.Docker().Client(),

		dockerWrapper:    internalClients.Docker(),
		runtimes:         runtimes,
		containers:       containers,
		settings:         settings,
		jobsEngine:       jobsEngine,
		jobsDrainTimeout: jobsDrainTimeout,
	}
}
