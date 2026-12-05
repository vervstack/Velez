package workers

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/network"
	"github.com/rs/zerolog/log"
	"github.com/sqlc-dev/pqtype"
	"go.redsock.ru/rerrors"
	"go.vervstack.ru/Velez/internal/clients/cluster_clients"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/storage"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/containers_queries"
)

type containersHeartbeat struct {
	state interface {
		IsStatefull() bool
		Nodes() storage.NodesStorage
		Containers() storage.ContainersStorage
		Environments() storage.EnvironmentsStorage
	}
	runtimes container_runtime.RuntimeResolver
	starter  sync.Once
	stopOnce sync.Once
	ticker   *time.Ticker
	done     chan struct{}
}

func NewContainersHeartbeat(
	clusterClients cluster_clients.ClusterClients,
	runtimes container_runtime.RuntimeResolver,
	interval time.Duration,
) Worker {
	return &containersHeartbeat{
		state:    clusterClients.StateManager(),
		runtimes: runtimes,
		ticker:   time.NewTicker(interval),
		done:     make(chan struct{}),
	}
}

func (c *containersHeartbeat) Start(ctx context.Context) {
	c.starter.Do(func() {
		var nodeID *int32

		run := func() {
			if !c.state.IsStatefull() {
				return
			}

			if nodeID == nil {
				resolvedNodeID, err := c.state.Nodes().GetOwnNodeId(ctx)
				if err != nil {
					log.Error().Err(err).Msg("error resolving containers heartbeat node")

					return
				}

				nodeID = &resolvedNodeID
			}

			err := c.heartbeat(ctx, *nodeID)
			if err != nil {
				log.Error().Err(err).Msg("error running containers heartbeat")
			}
		}

		run()

		for {
			select {
			case <-c.done:
				return
			case <-ctx.Done():
				return
			case <-c.ticker.C:
				run()
			}
		}
	})
}

func (c *containersHeartbeat) Stop() error {
	c.stopOnce.Do(func() {
		c.ticker.Stop()
		close(c.done)
	})

	return nil
}

func (c *containersHeartbeat) heartbeat(ctx context.Context, nodeID int32) error {
	containersStorage := c.state.Containers()

	known, err := containersStorage.ListContainersByNode(ctx, nodeID)
	if err != nil {
		return rerrors.Wrap(err, "error listing observed containers")
	}

	knownByID := make(map[string]containers_queries.ListContainersByNodeRow, len(known))
	for _, item := range known {
		knownByID[item.DockerID] = item
	}

	seen, err := c.observeEnvironments(ctx, nodeID, knownByID, containersStorage)
	if err != nil {
		return rerrors.Wrap(err)
	}

	deleteParams := containers_queries.DeleteMissingContainersParams{NodeID: nodeID, KeepIds: seen}

	err = containersStorage.DeleteMissingContainers(ctx, deleteParams)
	if err != nil {
		return rerrors.Wrap(err, "error deleting missing observed containers")
	}

	return nil
}

func (c *containersHeartbeat) observeEnvironments(
	ctx context.Context,
	nodeID int32,
	knownByID map[string]containers_queries.ListContainersByNodeRow,
	containersStorage storage.ContainersStorage,
) ([]string, error) {
	environments, err := c.state.Environments().ListEnvironments(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing environments")
	}

	seen := make([]string, 0, len(knownByID))

	for _, environment := range environments {
		runtime, runtimeErr := c.runtimes.Runtime(ctx, environment.Name)
		if runtimeErr != nil {
			return nil, rerrors.Wrapf(runtimeErr, "error resolving container runtime for environment %s", environment.Name)
		}

		listed, listErr := runtime.ListAllContainers(ctx, 0)
		if listErr != nil {
			return nil, rerrors.Wrapf(listErr, "error listing containers for environment %s", environment.Name)
		}

		for _, summary := range listed {
			seen = append(seen, summary.ID)

			err = c.observeContainer(ctx, nodeID, summary, runtime, knownByID, containersStorage)
			if err != nil {
				log.Error().Err(err).Str("container_id", summary.ID).Msg("error observing container heartbeat")

				continue
			}
		}
	}

	return seen, nil
}

func (c *containersHeartbeat) observeContainer(
	ctx context.Context,
	nodeID int32,
	summary container.Summary,
	runtime container_runtime.ContainerRuntime,
	knownByID map[string]containers_queries.ListContainersByNodeRow,
	containersStorage storage.ContainersStorage,
) error {
	info, found, err := runtime.InspectAny(ctx, summary.ID)
	if err != nil {
		return rerrors.Wrapf(err, "error inspecting container %s", summary.ID)
	}

	if !found {
		return nil
	}

	runtimeSnapshot := containerRuntimeData{
		Env: inspectEnvironment(info), Labels: inspectLabels(info), CreatedAt: inspectCreatedAt(info),
		Ports: summary.Ports, Networks: inspectNetworks(info), Mounts: info.Mounts,
	}

	runtimeData, err := json.Marshal(runtimeSnapshot)
	if err != nil {
		return rerrors.Wrap(err, "error marshaling container runtime data")
	}

	data := pqtype.NullRawMessage{RawMessage: runtimeData, Valid: true}

	if previous, exists := knownByID[summary.ID]; exists {
		if !isObservedChanged(previous, summary.State, runtimeSnapshot) {
			return nil
		}

		update := containers_queries.UpdateObservedContainerParams{
			NodeID: nodeID, DockerID: summary.ID, Status: summary.State, Runtime: data,
		}

		err = containersStorage.UpdateObservedContainer(ctx, update)
		if err != nil {
			return rerrors.Wrap(err, "error updating observed container")
		}

		return nil
	}

	name := ""
	if len(summary.Names) != 0 {
		name = strings.TrimPrefix(summary.Names[0], "/")
	}

	environment := ""
	if info.Config != nil {
		environment = info.Config.Labels[labels.SuffixLabel]
	}

	params := containers_queries.InsertObservedContainerParams{
		NodeID: nodeID, DockerID: summary.ID, Name: name, Image: summary.Image,
		Status: summary.State, Environment: environment, Runtime: data,
	}

	err = containersStorage.InsertObservedContainer(ctx, params)
	if err != nil {
		return rerrors.Wrap(err, "error inserting observed container")
	}

	return nil
}

type containerRuntimeData struct {
	Env       []string                             `json:"env"`
	Labels    map[string]string                    `json:"labels"`
	CreatedAt string                               `json:"created_at"`
	Ports     []container.Port                     `json:"ports"`
	Networks  map[string]*network.EndpointSettings `json:"networks"`
	Mounts    []container.MountPoint               `json:"mounts"`
}

func inspectCreatedAt(info container.InspectResponse) string {
	return info.Created
}

func inspectLabels(info container.InspectResponse) map[string]string {
	if info.Config == nil {
		return nil
	}

	return info.Config.Labels
}

func inspectEnvironment(info container.InspectResponse) []string {
	if info.Config == nil {
		return nil
	}

	return info.Config.Env
}

func inspectNetworks(info container.InspectResponse) map[string]*network.EndpointSettings {
	if info.NetworkSettings == nil {
		return nil
	}

	return info.NetworkSettings.Networks
}

func isObservedChanged(
	previous containers_queries.ListContainersByNodeRow, state string, snapshot containerRuntimeData,
) bool {
	if previous.Status != state || !previous.Runtime.Valid || len(previous.Runtime.RawMessage) == 0 {
		return true
	}

	var previousRuntime containerRuntimeData

	err := json.Unmarshal(previous.Runtime.RawMessage, &previousRuntime)
	if err != nil {
		return true
	}

	return !reflect.DeepEqual(previousRuntime, snapshot)
}
