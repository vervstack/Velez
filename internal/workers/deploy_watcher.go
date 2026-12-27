package workers

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/rs/zerolog/log"
	"github.com/sqlc-dev/pqtype"
	"go.redsock.ru/rerrors"
	"golang.org/x/sync/errgroup"
	"google.golang.org/protobuf/proto"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/cluster_clients"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/containers_queries"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/deployments_queries"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/tasks_queries"
)

const (
	// taskWatchTimeout bounds how long one scheduled deployment blocks waiting
	// for its create_smerd/upgrade_smerd task to reach a terminal status. Same
	// safety-net role as velez_api_impl's upgradeSmerdWatchTimeout, and sized
	// to it: upgrade_smerd is the slower of the two actions this worker runs.
	taskWatchTimeout = 600 * time.Second
)

// taskRunner is the slice of jobs.Engine this worker needs: enqueue a task
// and follow it to a terminal status.
type taskRunner interface {
	Enqueue(ctx context.Context, entityId, action string, initialContext any) (tasks_queries.VelezTask, error)
	WatchAfter(ctx context.Context, entityId, action string, afterTaskId int64) <-chan tasks_queries.VelezTask
}

// deploymentsStorageResolver yields the deployments storage of whatever
// backend is currently live, re-resolved per call so an enable_statefull
// swap is observed without a restart. Mirrors
// verv_services.VervServicesServiceImpl.environments() and the taskRunner interface above.
type deploymentsStorageResolver interface {
	Deployments() storage.DeploymentsStorage
	Containers() storage.ContainersStorage
	Nodes() storage.NodesStorage
	IsStatefull() bool
}

// deploymentReconciler re-registers running containers left without a live
// deployment row. Statefull mode only; a no-op otherwise.
type deploymentReconciler interface {
	Reconcile(ctx context.Context) error
}

type deployWatcher struct {
	// jobsEngine replaces the deleted internal/pipelines.Pipeliner: scheduled
	// deployments and upgrades are enqueued as durable tasks and awaited
	// synchronously, mirroring velez_api_impl's CreateSmerd/UpgradeSmerd
	// facades. The environment no longer has to be resolved into a Docker
	// suffix here - create_smerd's own jobs re-resolve it from the persisted
	// request at run time.
	jobsEngine    taskRunner
	vervonomicons jobs.VervonomiconProvider
	dataStorage   deploymentsStorageResolver
	nodes         interface{ Nodes() storage.NodesStorage }
	// runtimes resolves a deployment's environment name into the
	// ContainerRuntime serving it, so the liveness check and the deletion
	// below stay scoped to the right environment instead of hitting the
	// daemon through an unsuffixed Docker client.
	runtimes container_runtime.RuntimeResolver
	// secretsStore is read (never written) by deploy() to look up the
	// docker-socket grant a github_runner enable flow may have left for this
	// exact deploy - see jobs.DockerSocketGrantSecretRef.
	secretsStore secrets.Store
	reconciler   deploymentReconciler

	nodeId int64

	starter  sync.Once
	stopOnce sync.Once
	ticker   *time.Ticker
	done     chan struct{}
}

func NewDeployWatcher(
	services service.Services,
	jobsEngine jobs.Engine,
	clusterClients cluster_clients.ClusterClients,
	runtimes container_runtime.RuntimeResolver,

	interval time.Duration,
) Worker {
	return &deployWatcher{
		jobsEngine:    jobsEngine,
		vervonomicons: services.StorageContainer(),
		dataStorage:   clusterClients.StateManager(),
		nodes:         clusterClients.StateManager(),
		runtimes:      runtimes,
		secretsStore:  services.Secrets(),
		reconciler:    jobs.NewDeploymentReconciler(services.StorageContainer(), runtimes),

		starter: sync.Once{},
		ticker:  time.NewTicker(interval),
		done:    make(chan struct{}),
	}
}

func (d *deployWatcher) Start(ctx context.Context) {
	d.starter.Do(func() {
		for {
			select {
			case <-d.done:
				return
			case <-d.ticker.C:
				nodeId, err := d.nodes.Nodes().GetOwnNodeId(ctx)
				if err != nil {
					log.Error().Err(err).Msg("error resolving deploy watcher node")

					continue
				}

				d.nodeId = int64(nodeId)

				list, err := d.listDeployments(ctx)
				if err != nil {
					if !rerrors.Is(err, user_errors.ErrServiceIsDisabled) {
						log.Error().Err(err).Msg("error listing deployments in deploy watcher")

						// TODO make it fail only when state is not available
						// retry via api handle
						return
					}

					continue
				}

				err = d.runBatches(ctx, list)
				if err != nil {
					log.Error().Err(err).Msg("error running deploy watcher")

					continue
				}

				err = d.reconciler.Reconcile(ctx)
				if err != nil {
					log.Error().Err(err).Msg("error reconciling deployments")
				}
			}
		}
	})
}

func (d *deployWatcher) Stop() error {
	d.stopOnce.Do(func() {
		d.ticker.Stop()
		close(d.done)
	})

	return nil
}

// runBatches runs the three batches side by side. A failing batch must not
// cancel its siblings: a scheduled deploy cut short that way is recorded as
// FAILED while its create_smerd task still runs to completion.
func (d *deployWatcher) runBatches(ctx context.Context, list deploymentsList) error {
	var g errgroup.Group

	g.Go(func() error { return d.processScheduledBatch(ctx, list.scheduled) })
	g.Go(func() error { return d.syncRunningBatch(ctx, list.active) })
	g.Go(func() error { return d.deleteBatch(ctx, list.scheduledDeletion) })

	err := g.Wait()
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

// deployments re-resolves the live deployments storage per call so an
// enable_statefull swap of the cluster state manager is observed without a
// restart. Mirrors verv_services.VervServicesServiceImpl.environments().
func (d *deployWatcher) deployments() storage.DeploymentsStorage {
	return d.dataStorage.Deployments()
}

type deploymentsList struct {
	scheduled         []domain.Deployment
	active            []domain.Deployment
	scheduledDeletion []domain.Deployment
}

func (d *deployWatcher) listDeployments(ctx context.Context) (deploymentsList, error) {
	listReq := domain.ListDeploymentsReq{
		NodeIds: []int64{d.nodeId},
		NotStatus: []deployments_queries.VelezDeploymentStatus{
			deployments_queries.VelezDeploymentStatusDELETED,
			deployments_queries.VelezDeploymentStatusFAILED,
		},
	}

	deployments, err := d.deployments().List(ctx, listReq)
	if err != nil {
		return deploymentsList{}, rerrors.Wrap(err, "error listing deployments")
	}

	var list deploymentsList

	for _, dep := range deployments {
		switch dep.Status {
		case deployments_queries.VelezDeploymentStatusSCHEDULEDDEPLOYMENT,
			deployments_queries.VelezDeploymentStatusSCHEDULEDUPGRADE:
			list.scheduled = append(list.scheduled, dep)
		case deployments_queries.VelezDeploymentStatusRUNNING:
			list.active = append(list.active, dep)
		case deployments_queries.VelezDeploymentStatusSCHEDULEDDELETION:
			list.scheduledDeletion = append(list.scheduledDeletion, dep)

		default:
			log.Error().Any("status", dep.Status).Msg("unknown deployment status in deploy watcher")
		}
	}

	return list, nil
}

func (d *deployWatcher) processScheduledBatch(ctx context.Context, scheduled []domain.Deployment) error {
	for _, dep := range scheduled {
		//	Step 1 - define what's needs to  be done - upgrade or new deployment
		//nolint:exhaustive
		switch dep.Status {
		case deployments_queries.VelezDeploymentStatusSCHEDULEDDEPLOYMENT:
			err := d.deploy(ctx, dep)
			if err != nil {
				return rerrors.Wrap(err)
			}
		case deployments_queries.VelezDeploymentStatusSCHEDULEDDELETION:
		case deployments_queries.VelezDeploymentStatusSCHEDULEDUPGRADE:
			err := d.upgrade(ctx, dep)
			if err != nil {
				return rerrors.Wrap(err)
			}
		}
	}

	return nil
}

// deploy launches a scheduled deployment through the create_smerd task.
// Unlike the pipeliner it replaces, the environment name is not resolved into
// a Docker suffix here: the persisted request carries the name, and
// create_smerd's container-creation job resolves it against the live
// environments storage when it runs.
func (d *deployWatcher) deploy(ctx context.Context, dep domain.Deployment) error {
	launch, err := d.specLaunch(ctx, dep)
	if err != nil {
		return rerrors.Wrap(err)
	}

	smerdReq := launch.CreateSmerd_Request

	updateStatusParams := deployments_queries.UpdateDeploymentStatusParams{
		Status: deployments_queries.VelezDeploymentStatusRUNNING,
		ID:     dep.Id,
	}

	initialContext := &velez_api.CreateSmerdTaskPayload{PortReservationId: launch.PortReservationId}
	initialContext.SetRequest(smerdReq)

	initialContext.AllowDockerSocket = d.allowDockerSocket(ctx, smerdReq.GetName())
	initialContext.Isolation = d.containerIsolation(ctx, smerdReq.GetName())

	// velez.tasks is UNIQUE (entity_id, action): scope the entity id by
	// environment so the same service name deployed into two environments
	// doesn't dedup onto one task. This worker deliberately never resolves the
	// environment name into a Docker suffix (create_smerd's own jobs do that
	// at run time), so the stored environment name is what scopes the key -
	// stable per environment and empty for the default one, which keeps the
	// historical bare-name id. TODO(#127): fold in the resolved suffix if this
	// worker ever gains access to environments storage.
	entityId := jobs.SmerdEntityID(smerdReq.GetEnvironment(), smerdReq.GetName())

	err = d.runTask(ctx, entityId, jobs.CreateSmerdAction, initialContext)
	if err != nil {
		log.Error().Err(err).Msg("error deploying smerd")

		updateStatusParams.Status = deployments_queries.VelezDeploymentStatusFAILED
	} else {
		err = d.linkCreatedContainer(ctx, dep, smerdReq)
		if err != nil {
			log.Error().Err(err).Msg("error linking deployed container")

			updateStatusParams.Status = deployments_queries.VelezDeploymentStatusFAILED
		}
	}

	err = d.deployments().UpdateDeploymentStatus(ctx, updateStatusParams)
	if err != nil {
		return rerrors.Wrap(err, "UpdateDeploymentStatus")
	}

	return nil
}

func (d *deployWatcher) linkCreatedContainer(
	ctx context.Context, deployment domain.Deployment, request *velez_api.CreateSmerd_Request,
) error {
	if !d.dataStorage.IsStatefull() {
		return nil
	}

	runtime, err := d.runtimes.Runtime(ctx, request.GetEnvironment())
	if err != nil {
		return rerrors.Wrap(err, "error resolving deployed container runtime")
	}

	info, found, err := runtime.InspectAny(ctx, request.GetName())
	if err != nil {
		return rerrors.Wrap(err, "error inspecting deployed container")
	}

	if !found || info.Config == nil || info.State == nil {
		return rerrors.New("deployed container is missing required inspect data")
	}

	nodeId, err := d.dataStorage.Nodes().GetOwnNodeId(ctx)
	if err != nil {
		return rerrors.Wrap(err, "error resolving deployed container node")
	}

	insertParams := containers_queries.InsertObservedContainerParams{
		Runtime: pqtype.NullRawMessage{RawMessage: runtimeSnapshot(info), Valid: true},
		NodeID:  nodeId, DockerID: info.ID, Name: strings.TrimPrefix(info.Name, "/"),
		Image: info.Config.Image, Status: info.State.Status, Environment: request.GetEnvironment(),
	}

	err = d.dataStorage.Containers().InsertObservedContainer(ctx, insertParams)
	if err != nil {
		return rerrors.Wrap(err, "error inserting deployed container")
	}

	linkParams := containers_queries.SetContainerDeploymentParams{
		NodeID: nodeId, DockerID: info.ID,
		DeploymentID: sql.NullInt64{Int64: deployment.Id, Valid: true},
	}

	err = d.dataStorage.Containers().SetContainerDeployment(ctx, linkParams)
	if err != nil {
		return rerrors.Wrap(err, "error setting deployed container deployment")
	}

	return nil
}

func runtimeSnapshot(info container.InspectResponse) []byte {
	data, err := json.Marshal(containerRuntimeData{
		Env: inspectEnvironment(info), Labels: inspectLabels(info), CreatedAt: inspectCreatedAt(info),
		Networks: inspectNetworks(info), Mounts: info.Mounts,
	})
	if err != nil {
		return []byte("{}")
	}

	return data
}

// allowDockerSocket reports whether serviceName carries a docker-socket
// grant - the Velez-internal secret runneraas.CreateRunner writes before
// scheduling a runner deploy, and the sole thing create_smerd.go's
// dockerSocketAccessor gate checks. A missing grant (the overwhelmingly
// common, non-runner case) is not an error, and any other lookup failure
// also resolves to false rather than block or fail an unrelated deploy over
// a secrets-store hiccup.
func (d *deployWatcher) allowDockerSocket(ctx context.Context, serviceName string) bool {
	_, err := d.secretsStore.Get(ctx, domain.DockerSocketGrantSecretRef(serviceName))
	if err != nil {
		if !rerrors.Is(err, user_errors.ErrSecretNotFound) {
			log.Error().Err(err).Str("service_name", serviceName).Msg("error checking docker socket grant")
		}

		return false
	}

	return true
}

// containerIsolation reads the Velez-internal isolation secret DindAPI writes
// before scheduling a dind deploy. A missing secret (every non-dind deploy) is
// not an error, and any other lookup failure resolves to UNSPECIFIED, same as
// allowDockerSocket.
func (d *deployWatcher) containerIsolation(ctx context.Context, serviceName string) velez_api.ContainerIsolation {
	value, err := d.secretsStore.Get(ctx, domain.ContainerIsolationSecretRef(serviceName))
	if err != nil {
		if !rerrors.Is(err, user_errors.ErrSecretNotFound) {
			log.Error().Err(err).Str("service_name", serviceName).Msg("error checking container isolation")
		}

		return velez_api.ContainerIsolation_CONTAINER_ISOLATION_UNSPECIFIED
	}

	switch value {
	case domain.ContainerIsolationSysbox:
		return velez_api.ContainerIsolation_CONTAINER_ISOLATION_SYSBOX
	case domain.ContainerIsolationPrivileged:
		return velez_api.ContainerIsolation_CONTAINER_ISOLATION_PRIVILEGED
	default:
		return velez_api.ContainerIsolation_CONTAINER_ISOLATION_UNSPECIFIED
	}
}

// upgrade upgrades a running deployment through the upgrade_smerd task. The
// stored specification's environment is now carried into the request - the
// pipeliner path read it for deployments but silently dropped it for
// upgrades, which made every upgrade implicitly target the default
// environment.
func (d *deployWatcher) upgrade(ctx context.Context, dep domain.Deployment) error {
	smerdReq, err := d.specRequest(ctx, dep)
	if err != nil {
		return rerrors.Wrap(err)
	}

	updateStatusParams := deployments_queries.UpdateDeploymentStatusParams{
		Status: deployments_queries.VelezDeploymentStatusRUNNING,
		ID:     dep.Id,
	}

	upgradeReq := &velez_api.UpgradeSmerd_Request{
		Name:        smerdReq.GetName(),
		Image:       smerdReq.GetImageName(),
		Environment: smerdReq.GetEnvironment(),
	}

	initialContext := &velez_api.UpgradeSmerdTaskPayload{
		UpgradeRequest: upgradeReq,
		ExtraEnv:       smerdReq.GetEnv(),
		ExtraNetworks:  smerdReq.GetSettings().GetNetwork(),
	}

	initialContext.AllowDockerSocket = d.allowDockerSocket(ctx, upgradeReq.GetName())
	initialContext.Isolation = d.containerIsolation(ctx, upgradeReq.GetName())

	appliedReq, err := d.appliedRequest(ctx, smerdReq)
	if err != nil {
		return rerrors.Wrap(err, "error resolving applied spec of the upgrade")
	}

	initialContext.RemovedEnv = removedEnvKeys(appliedReq.GetEnv(), smerdReq.GetEnv())
	initialContext.ExtraLabels, initialContext.RemovedLabels = upgradeLabelChanges(
		appliedReq.GetLabels(), smerdReq.GetLabels())

	// Scope the entity id by environment - see the note in deploy(). TODO(#127).
	entityId := jobs.SmerdEntityID(upgradeReq.GetEnvironment(), upgradeReq.GetName())

	action := jobs.UpgradeSmerdAction

	var taskContext jobs.TaskContext = initialContext

	if d.vervonomicons != nil {
		if !slices.EqualFunc(appliedReq.GetSettings().GetPorts(), smerdReq.GetSettings().GetPorts(), equalPorts) {
			initialContext.PortsOverride = &velez_api.UpgradeSmerdTaskPayload_PortsOverride{
				Ports: smerdReq.GetSettings().GetPorts(),
			}
		}

		syncPayload, prepareErr := jobs.PrepareVervonomiconSync(ctx, d.vervonomicons, d.runtimes, initialContext, true, true)
		if prepareErr != nil {
			return rerrors.Wrap(prepareErr)
		}

		if syncPayload != nil {
			action = jobs.SyncVervonomiconAction
			taskContext = syncPayload
		} else {
			initialContext.PortsOverride = nil
		}
	}

	if action == jobs.UpgradeSmerdAction {
		if !slices.EqualFunc(appliedReq.GetSettings().GetPorts(), smerdReq.GetSettings().GetPorts(), equalPorts) {
			ports := smerdReq.GetSettings().GetPorts()

			initialContext.PortsOverride = &velez_api.UpgradeSmerdTaskPayload_PortsOverride{
				Ports: ports,
			}
		}

		if !slices.EqualFunc(appliedReq.GetSettings().GetVolumes(), smerdReq.GetSettings().GetVolumes(), equalVolumes) {
			volumes := smerdReq.GetSettings().GetVolumes()

			initialContext.VolumesOverride = &velez_api.UpgradeSmerdTaskPayload_VolumesOverride{
				Volumes: volumes,
			}
		}

		isDind := smerdReq.GetLabels()[labels.DindInstanceLabel] == "true"
		if smerdReq.Command != nil && (isDind || smerdReq.GetCommand() != appliedReq.GetCommand()) {
			initialContext.CommandOverride = smerdReq.Command
		}

		if isDind {
			initialContext.StopOldFirst = true
		}

		initialContext.RemovedNetworks = removedNetworkKeys(
			appliedReq.GetSettings().GetNetwork(),
			smerdReq.GetSettings().GetNetwork(),
		)
	}

	err = d.runTask(ctx, entityId, action, taskContext)
	if err != nil {
		log.Error().Err(err).Msg("error upgrading smerd")

		updateStatusParams.Status = deployments_queries.VelezDeploymentStatusFAILED
	}

	err = d.deployments().UpdateDeploymentStatus(ctx, updateStatusParams)
	if err != nil {
		return rerrors.Wrap(err, "UpdateDeploymentStatus")
	}

	return nil
}

func equalPorts(a, b *velez_api.Port) bool {
	return proto.Equal(a, b)
}

func equalVolumes(a, b *velez_api.Volume) bool {
	return proto.Equal(a, b)
}

// appliedRequest is the specification of the service's applied (RUNNING,
// newest) deployment; nil when there is none to diff a scheduled spec against.
// The upgrade task otherwise only merges env and labels over the old
// container's, so what a scheduled spec dropped would come back.
func (d *deployWatcher) appliedRequest(
	ctx context.Context, scheduled *velez_api.CreateSmerd_Request,
) (*velez_api.CreateSmerd_Request, error) {
	listReq := domain.ListDeploymentsReq{
		ServiceName: scheduled.GetName(),
		NotStatus: []deployments_queries.VelezDeploymentStatus{
			deployments_queries.VelezDeploymentStatusSCHEDULEDDEPLOYMENT,
			deployments_queries.VelezDeploymentStatusSCHEDULEDUPGRADE,
			deployments_queries.VelezDeploymentStatusSCHEDULEDDELETION,
			deployments_queries.VelezDeploymentStatusFAILED,
			deployments_queries.VelezDeploymentStatusDELETED,
		},
	}

	applied, err := d.deployments().List(ctx, listReq)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing applied deployments")
	}

	if len(applied) == 0 {
		return nil, nil
	}

	newest := slices.MaxFunc(applied, func(a, b domain.Deployment) int {
		return cmp.Compare(a.Id, b.Id)
	})

	appliedReq, err := d.specRequest(ctx, newest)
	if err != nil {
		return nil, rerrors.Wrap(err, "error reading applied spec")
	}

	return appliedReq, nil
}

// upgradeLabelChanges are the labels a scheduled upgrade's spec changes
// relative to the applied one: the ones set to a new value, and the ones
// marked for removal with an empty value (the spec of a container-derived
// deployment carries no labels, so a removal cannot be told from absence).
// Unchanged labels are left to the old container - they can be newer than the spec.
func upgradeLabelChanges(applied, scheduled map[string]string) (map[string]string, []string) {
	changed := make(map[string]string)

	var removed []string

	for key, value := range scheduled {
		if value == "" {
			removed = append(removed, key)

			continue
		}

		appliedValue, isApplied := applied[key]
		if !isApplied || appliedValue != value {
			changed[key] = value
		}
	}

	slices.Sort(removed)

	return changed, removed
}

// removedNetworkKeys returns the sorted network names present in applied and absent from scheduled.
func removedNetworkKeys(applied, scheduled []*velez_api.NetworkBind) []string {
	kept := make(map[string]struct{}, len(scheduled))
	for _, bind := range scheduled {
		kept[bind.GetNetworkName()] = struct{}{}
	}

	var removed []string

	for _, bind := range applied {
		name := bind.GetNetworkName()
		if _, isKept := kept[name]; !isKept && name != "" {
			removed = append(removed, name)
		}
	}

	slices.Sort(removed)

	return slices.Compact(removed)
}

// removedEnvKeys returns the sorted keys present in applied and absent from scheduled.
func removedEnvKeys(applied, scheduled map[string]string) []string {
	var removed []string

	for key := range applied {
		_, isKept := scheduled[key]
		if !isKept {
			removed = append(removed, key)
		}
	}

	slices.Sort(removed)

	return removed
}

func (d *deployWatcher) syncRunningBatch(ctx context.Context, active []domain.Deployment) error {
	for _, dep := range active {
		smerdReq, err := d.specRequest(ctx, dep)
		if rerrors.Is(err, user_errors.ErrStorageNotFound) {
			// A deployment derived from a container has no spec once that container is gone.
			continue
		}

		if err != nil {
			return rerrors.Wrap(err, "error getting spec for running deployment")
		}

		runtime, err := d.runtimes.Runtime(ctx, smerdReq.GetEnvironment())
		if err != nil {
			log.Error().Err(err).Str("container", smerdReq.GetName()).Msg("error resolving container runtime")

			continue
		}

		running, err := d.isDeploymentRunning(ctx, runtime, dep, smerdReq)
		if err != nil {
			log.Error().Err(err).Str("container", smerdReq.GetName()).Msg("error inspecting container")

			continue
		}

		if running {
			continue
		}

		updateStatusParams := deployments_queries.UpdateDeploymentStatusParams{
			Status: deployments_queries.VelezDeploymentStatusFAILED,
			ID:     dep.Id,
		}

		err = d.deployments().UpdateDeploymentStatus(ctx, updateStatusParams)
		if err != nil {
			return rerrors.Wrap(err, "error marking deployment as failed")
		}
	}

	return nil
}

func (d *deployWatcher) isDeploymentRunning(
	ctx context.Context, runtime container_runtime.ContainerRuntime,
	dep domain.Deployment, req *velez_api.CreateSmerd_Request,
) (bool, error) {
	running, found, err := runtime.IsContainerRunning(ctx, req.GetName())
	if err != nil {
		return false, rerrors.Wrap(err)
	}

	if found || !d.dataStorage.IsStatefull() {
		return running, nil
	}

	list, err := d.dataStorage.Containers().ListContainersByDeployment(ctx, sql.NullInt64{Int64: dep.Id, Valid: true})
	if err != nil {
		return false, rerrors.Wrap(err)
	}

	for _, item := range list {
		if item.Name == req.GetName() {
			info, exists, inspectErr := runtime.InspectAny(ctx, item.DockerID)
			if inspectErr != nil {
				return false, rerrors.Wrap(inspectErr)
			}

			return exists && info.State != nil && info.State.Running, nil
		}
	}

	return false, nil
}

func (d *deployWatcher) deleteBatch(ctx context.Context, deletion []domain.Deployment) error {
	for _, dep := range deletion {
		smerdReq, err := d.specRequest(ctx, dep)
		if err != nil {
			return rerrors.Wrap(err, "error getting spec for deletion")
		}

		runtime, err := d.runtimes.Runtime(ctx, smerdReq.GetEnvironment())
		if err != nil {
			log.Error().Err(err).Str("container", smerdReq.GetName()).Msg("error resolving container runtime")

			continue
		}

		err = runtime.Remove(ctx, smerdReq.GetName())
		if err != nil {
			log.Error().Err(err).Str("container", smerdReq.GetName()).Msg("error removing container")

			continue
		}

		updateStatusParams := deployments_queries.UpdateDeploymentStatusParams{
			Status: deployments_queries.VelezDeploymentStatusDELETED,
			ID:     dep.Id,
		}

		err = d.deployments().UpdateDeploymentStatus(ctx, updateStatusParams)
		if err != nil {
			return rerrors.Wrap(err, "error marking deployment as deleted")
		}
	}

	return nil
}

// specRequest loads a deployment's persisted specification and decodes the
// CreateSmerd request embedded in it.
func (d *deployWatcher) specRequest(
	ctx context.Context, dep domain.Deployment,
) (*velez_api.CreateSmerd_Request, error) {
	launch, err := d.specLaunch(ctx, dep)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return launch.CreateSmerd_Request, nil
}

func (d *deployWatcher) specLaunch(ctx context.Context, dep domain.Deployment) (domain.LaunchSmerd, error) {
	spec, err := d.deployments().GetSpecificationById(ctx, dep.SpecId)
	if err != nil {
		return domain.LaunchSmerd{}, rerrors.Wrap(err, "GetSpecificationById")
	}

	launch := domain.LaunchSmerd{CreateSmerd_Request: &velez_api.CreateSmerd_Request{}}

	err = json.Unmarshal(spec.VervPayload.RawMessage, &launch)
	if err != nil {
		return domain.LaunchSmerd{}, rerrors.Wrap(err, "error unmarshaling spec")
	}

	return launch, nil
}

// runTask enqueues action for entityId and blocks until the task reaches a
// terminal status - the synchronous facade over the jobs engine that
// velez_api_impl's CreateSmerd/UpgradeSmerd RPCs also put in front of it,
// keeping this worker's "run it and report success or failure" contract
// unchanged from the pipeliner it replaced.
func (d *deployWatcher) runTask(ctx context.Context, entityId, action string, initialContext any) error {
	task, err := d.jobsEngine.Enqueue(jobs.WithInternalEnqueue(ctx), entityId, action, initialContext)
	if err != nil {
		return rerrors.Wrapf(err, "error enqueuing %s task", action)
	}

	watchCtx, cancel := context.WithTimeout(ctx, taskWatchTimeout)
	defer cancel()

	var finalTask tasks_queries.VelezTask

	for task := range d.jobsEngine.WatchAfter(watchCtx, entityId, action, task.ID-1) {
		finalTask = task
	}

	isDone := finalTask.Status == tasks_queries.VelezTaskStatusDONE
	isFailed := finalTask.Status == tasks_queries.VelezTaskStatusFAILED

	if !isDone && !isFailed && watchCtx.Err() != nil {
		return rerrors.Wrapf(
			watchCtx.Err(),
			"timed out waiting for %s task, last status: %q",
			action,
			finalTask.Status,
		)
	}

	if isFailed {
		return rerrors.Wrap(user_errors.ErrTaskFailed, finalTask.Error.String)
	}

	if !isDone {
		return rerrors.Wrap(user_errors.ErrDeployWatchClosed)
	}

	return nil
}
