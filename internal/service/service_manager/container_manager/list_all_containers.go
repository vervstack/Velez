package container_manager

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/network"
	errors "go.redsock.ru/rerrors"
	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/docker/dockerutils/network_owner"
	"go.vervstack.ru/Velez/internal/clients/node_clients/docker/dockerutils/parser"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/storage/environments"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/containers_queries"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// ListContainers lists every container on the daemon backing
// req.Environment, registered with Velez or not - unlike ListSmerds, there
// is no CreatedWithVelezLabel/Sidecar filtering, matching
// ContainerRuntime.ListAllContainers (see its doc comment for why that's
// daemon-wide by design). req.GetFilters() are applied AND-combined before
// a container is added to the response.
func (c *ContainerServiceImpl) ListContainers(
	ctx context.Context,
	req *velez_api.ListContainers_Request,
) (*velez_api.ListContainers_Response, error) {
	if c.containers != nil && c.containers.IsStatefull() {
		return c.listClusterContainers(ctx, req)
	}

	return c.ListLiveContainers(ctx, req)
}

func (c *ContainerServiceImpl) ListLiveContainers(
	ctx context.Context, req *velez_api.ListContainers_Request,
) (*velez_api.ListContainers_Response, error) {
	runtime, err := c.runtimes.Runtime(ctx, req.GetEnvironment())
	if err != nil {
		return nil, errors.Wrap(err, "error resolving environment")
	}

	cl, err := runtime.ListAllContainers(ctx, req.GetLimit())
	if err != nil {
		return nil, errors.Wrap(err, "error listing containers")
	}

	boundServices, err := c.boundServiceNames(ctx, req.GetEnvironment())
	if err != nil {
		return nil, errors.Wrap(err, "error resolving container bindings")
	}

	resp := &velez_api.ListContainers_Response{
		Containers: make([]*velez_api.DockerContainer, 0, len(cl)),
	}

	owners := network_owner.OwnerIds(cl)
	replaced := replacedContainerIds(cl)

	for _, cont := range cl {
		dc := &velez_api.DockerContainer{
			Id:           cont.ID,
			ImageName:    cont.Image,
			Status:       velez_api.Smerd_Status(velez_api.Smerd_Status_value[cont.State]),
			CreatedAt:    &timestamppb.Timestamp{Seconds: cont.Created},
			Labels:       cont.Labels,
			Ports:        parser.ToPortsSlice(cont.Ports),
			Mounts:       toMounts(cont.Mounts),
			IsRegistered: cont.Labels[labels.CreatedWithVelezLabel] == labelTrue,

			SuggestedPattern: suggestedPattern(cont.Image),
		}

		if domain.IsVelezImage(cont.Image) {
			dc.IsRegistered = true
		}

		if len(cont.Names) != 0 {
			dc.Name = cont.Names[0][1:]
		}

		if cont.NetworkSettings != nil {
			dc.Networks = toNetworkBinds(cont.ID, cont.NetworkSettings.Networks)
		}

		ownerId, isShared := owners[cont.ID]
		if isShared {
			dc.NetworkOwnerContainerId = &ownerId
		}

		replacedBy, isReplaced := replaced[cont.ID]
		if isReplaced {
			dc.ReplacedByContainerId = &replacedBy
		}

		svc, isLabelled := cont.Labels[labels.VervServiceLabel]
		if isLabelled {
			dc.LinkedServiceName = &svc
		}

		boundSvc, isBound := boundServices[dc.GetName()]
		if !isLabelled && isBound {
			dc.LinkedServiceName = &boundSvc
			dc.IsRegistered = true
		}

		if !matchesContainerFilters(dc, req.GetFilters()) {
			continue
		}

		resp.Containers = append(resp.Containers, dc)
	}

	return resp, nil
}

func (c *ContainerServiceImpl) listClusterContainers(
	ctx context.Context, req *velez_api.ListContainers_Request,
) (*velez_api.ListContainers_Response, error) {
	environment := req.GetEnvironment()
	if environment == "" {
		environment = environments.DefaultEnvironmentName
	}

	rows, err := c.containers.Containers().ListObservedContainers(ctx, environment)
	if err != nil {
		return nil, errors.Wrap(err, "error listing observed containers")
	}

	limit := int(req.GetLimit())
	if limit > 0 && len(rows) > limit {
		rows = rows[:limit]
	}

	response := &velez_api.ListContainers_Response{Containers: make([]*velez_api.DockerContainer, 0, len(rows))}
	for _, row := range rows {
		dockerContainer, decodeErr := clusterDockerContainer(row)
		if decodeErr != nil {
			return nil, errors.Wrap(decodeErr, "error decoding observed container runtime")
		}

		if !matchesContainerFilters(dockerContainer, req.GetFilters()) {
			continue
		}

		response.Containers = append(response.Containers, dockerContainer)
	}

	return response, nil
}

func clusterDockerContainer(row containers_queries.ListObservedContainersRow) (*velez_api.DockerContainer, error) {
	var runtimeData struct {
		Env       []string                             `json:"env"`
		Labels    map[string]string                    `json:"labels"`
		CreatedAt string                               `json:"created_at"`
		Ports     []container.Port                     `json:"ports"`
		Networks  map[string]*network.EndpointSettings `json:"networks"`
		Mounts    []container.MountPoint               `json:"mounts"`
	}

	if row.Runtime.Valid {
		err := json.Unmarshal(row.Runtime.RawMessage, &runtimeData)
		if err != nil {
			return nil, errors.Wrap(err)
		}
	}

	createdAt, parseErr := time.Parse(time.RFC3339Nano, runtimeData.CreatedAt)
	if parseErr != nil {
		createdAt = row.UpdatedAt
	}

	containerStatus := velez_api.Smerd_Status(velez_api.Smerd_Status_value[row.Status])
	dockerContainer := &velez_api.DockerContainer{
		Id: row.DockerID, Name: row.Name, ImageName: row.Image, Status: containerStatus,
		CreatedAt: timestamppb.New(createdAt),
		Env:       envMap(runtimeData.Env), Labels: runtimeData.Labels, Ports: parser.ToPortsSlice(runtimeData.Ports),
		Networks: toNetworkBinds(row.DockerID, runtimeData.Networks), Mounts: toMounts(runtimeData.Mounts),
		IsRegistered: row.DeploymentID.Valid || runtimeData.Labels[labels.CreatedWithVelezLabel] == labelTrue,
		NodeId:       strconv.FormatInt(int64(row.NodeID), 10), NodeName: row.NodeName,
		SuggestedPattern: suggestedPattern(row.Image),
	}

	if row.ServiceName.Valid {
		dockerContainer.LinkedServiceName = &row.ServiceName.String
	}

	if domain.IsVelezImage(row.Image) {
		dockerContainer.IsRegistered = true
	}

	return dockerContainer, nil
}

func envMap(values []string) map[string]string {
	result := make(map[string]string, len(values))
	for _, value := range values {
		key, envValue, found := strings.Cut(value, "=")
		if found {
			result[key] = envValue
		}
	}

	return result
}
