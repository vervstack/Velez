// Package couchdbaas implements service.CouchdbService for CouchDB-as-a-Service.
package couchdbaas

import (
	"context"
	"net"
	"strconv"
	"strings"
	"sync"

	"github.com/docker/docker/api/types/container"
	"github.com/rs/zerolog/log"
	"go.redsock.ru/rerrors"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/types/known/timestamppb"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/couchdb"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/patterns"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
	"go.vervstack.ru/Velez/internal/storage/environments"
)

const (
	ActionCreateCouchdbInstance = "create_couchdb_instance"
	ActionDropCouchdbInstance   = "drop_couchdb_instance"
	defaultAdminUsername        = "admin"
	resourceTypeCouchdb         = "couchdb"
	maxServices                 = 1000000
	labelTrue                   = "true"
)

type VcnNodes interface {
	ListNodes(ctx context.Context) ([]domain.VcnNode, error)
}

type Service struct {
	storage            storage.Storage
	vervServices       service.VervServicesService
	secrets            secrets.Store
	jobsEngine         jobs.Engine
	runtime            container_runtime.RuntimeResolver
	vcnNodes           VcnNodes
	replMu             sync.Mutex
	newCouchHTTPClient func(container_runtime.ContainerRuntime, string) couchHTTPClient
}

// New constructs a CouchdbService.
func New(
	store storage.Storage,
	vervServices service.VervServicesService,
	secretsStore secrets.Store,
	jobsEngine jobs.Engine,
	runtime container_runtime.RuntimeResolver,
	vcnNodes VcnNodes,
) *Service {
	return &Service{
		storage:      store,
		vervServices: vervServices,
		secrets:      secretsStore,
		jobsEngine:   jobsEngine,
		runtime:      runtime,
		vcnNodes:     vcnNodes,
		newCouchHTTPClient: func(rt container_runtime.ContainerRuntime, containerID string) couchHTTPClient {
			return &execCouchHTTPClient{runtime: rt, containerID: containerID}
		},
	}
}

func (s *Service) CreateInstance(
	ctx context.Context, req *velez_api.CreateCouchdbInstance_Request,
) (*velez_api.CreateCouchdbInstance_Response, error) {
	if req == nil {
		return nil, rerrors.Wrap(user_errors.ErrCouchdbRequestRequired)
	}

	err := domain.ValidateInstanceName(req.GetName())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	if req.Port != nil {
		err = user_errors.ValidatePublishedPort(req.IsPortPublished, req.Port)
		if err != nil {
			return nil, rerrors.Wrap(err)
		}
	}

	serviceName := labels.CouchdbNamePrefix + req.GetName()
	payload := &velez_api.CreateCouchdbInstanceTaskPayload{
		Request: req,
	}

	_, err = s.jobsEngine.EnqueueReplacing(ctx, serviceName, ActionCreateCouchdbInstance, payload)
	if err != nil {
		return nil, rerrors.Wrap(err, "error enqueueing create_couchdb_instance")
	}

	resp := &velez_api.CreateCouchdbInstance_Response{
		EntityId: serviceName,
		Action:   ActionCreateCouchdbInstance,
	}

	return resp, nil
}

func (s *Service) ListInstances(ctx context.Context) (*velez_api.ListCouchdbInstances_Response, error) {
	rows, err := s.storage.CouchdbInstances().ListCouchdbInstances(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing couchdb instances")
	}

	svcReq := domain.ListServicesReq{IncludeInternal: true, Paging: domain.Paging{Limit: maxServices}}

	services, err := s.vervServices.List(ctx, svcReq)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing services")
	}

	svcByID := make(map[int64]domain.ServiceBaseInfo, len(services.Services))
	for _, svc := range services.Services {
		stored, getErr := s.storage.Services().GetByName(ctx, svc.Name)
		if getErr != nil {
			continue
		}

		svcByID[stored.ID] = svc
	}

	instances := make([]*velez_api.CouchdbInstance, 0, len(rows))
	for _, row := range rows {
		svc, ok := svcByID[row.ServiceId]
		if !ok {
			continue
		}

		bareName := strings.TrimPrefix(svc.Name, labels.CouchdbNamePrefix)
		displayName := svc.DisplayName

		if displayName == "" {
			displayName = bareName
		}

		inst := &velez_api.CouchdbInstance{
			Name:          svc.Name,
			Port:          uint32(row.Port),
			AdminUsername: row.AdminUsername,
			Environment:   svc.Env,
			Status:        svc.Status,
			CreatedAt:     timestamppb.New(row.CreatedAt),
			DisplayName:   displayName,
		}

		runtime, runtimeErr := s.runtime.Runtime(ctx, svc.Env)
		if runtimeErr != nil {
			return nil, rerrors.Wrap(runtimeErr, "error resolving container runtime")
		}

		listReq := &velez_api.ListSmerds_Request{
			Environment: svc.Env,
			Label:       map[string]string{labels.VervServiceLabel: svc.Name},
		}

		containers, listErr := runtime.ListContainers(ctx, listReq)
		if listErr != nil {
			return nil, rerrors.Wrap(listErr, "error listing couchdb containers")
		}

		for _, container := range containers {
			if container.Labels[labels.VervServiceLabel] != svc.Name {
				continue
			}

			for _, port := range container.Ports {
				if port.PrivatePort == couchdb.DefaultContainerPort && port.Type == "tcp" && port.PublicPort != 0 {
					exposed := uint32(port.PublicPort)

					inst.ExposedPort = &exposed

					break
				}
			}
		}

		instances = append(instances, inst)
	}

	resp := &velez_api.ListCouchdbInstances_Response{
		Instances: instances,
		Total:     uint32(len(instances)),
	}

	return resp, nil
}

func (s *Service) DropInstance(
	ctx context.Context, name string,
) (*velez_api.DropCouchdbInstance_Response, error) {
	if name == "" {
		return nil, rerrors.Wrap(user_errors.ErrCouchdbRequestRequired)
	}

	serviceName := normalizeServiceName(name)
	payload := &velez_api.DropCouchdbInstanceTaskPayload{
		Name: serviceName,
	}

	_, err := s.jobsEngine.EnqueueReplacing(ctx, serviceName, ActionDropCouchdbInstance, payload)
	if err != nil {
		return nil, rerrors.Wrap(err, "error enqueueing drop_couchdb_instance")
	}

	resp := &velez_api.DropCouchdbInstance_Response{
		EntityId: serviceName,
		Action:   ActionDropCouchdbInstance,
	}

	return resp, nil
}

func (s *Service) GetInstanceCredentials(
	ctx context.Context, name string,
) (*velez_api.GetCouchdbInstanceCredentials_Response, error) {
	if name == "" {
		return nil, rerrors.Wrap(user_errors.ErrCouchdbRequestRequired)
	}

	serviceName := normalizeServiceName(name)
	bareName := strings.TrimPrefix(serviceName, labels.CouchdbNamePrefix)

	svc, err := s.vervServices.Get(ctx, domain.GetServiceReq{Name: serviceName})
	if err != nil {
		return nil, rerrors.Wrap(err, "error getting couchdb service")
	}

	row, err := s.storage.CouchdbInstances().GetCouchdbInstanceByServiceID(ctx, svc.ID)
	if err != nil {
		return nil, rerrors.Wrap(err, "error getting couchdb instance")
	}

	password, err := s.secrets.Get(ctx, domain.CouchdbAdminPasswordSecretRef(bareName))
	if err != nil {
		return nil, rerrors.Wrap(err, "error reading couchdb admin password")
	}

	internalURL := "http://" + net.JoinHostPort(serviceName, strconv.Itoa(couchdb.DefaultContainerPort))
	resp := &velez_api.GetCouchdbInstanceCredentials_Response{
		AdminUsername: row.AdminUsername,
		AdminPassword: password,
		InternalUrl:   internalURL,
	}

	fauxton := internalURL + "/_utils"

	runtime, err := s.runtime.Runtime(ctx, svc.Env)
	if err != nil {
		return nil, rerrors.Wrap(err, "error resolving container runtime")
	}

	filter := map[string]string{labels.VervServiceLabel: serviceName}
	listReq := &velez_api.ListSmerds_Request{Environment: svc.Env, Label: filter}

	containers, err := runtime.ListContainers(ctx, listReq)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing couchdb containers")
	}

	environment, err := environments.Resolve(ctx, s.storage.Environments(), svc.Env)
	if err != nil {
		return nil, rerrors.Wrap(err, "error getting environment")
	}

	host := environment.PublishedHost("")
	if host == "" {
		md, _ := metadata.FromIncomingContext(ctx)
		for _, key := range []string{"x-forwarded-host", ":authority"} {
			values := md.Get(key)
			if len(values) == 0 {
				continue
			}

			host = strings.TrimSpace(values[0])

			parsed, _, splitErr := net.SplitHostPort(host)
			if splitErr == nil {
				host = parsed
			} else {
				host = strings.Trim(host, "[]")
			}

			break
		}
	}

	for _, container := range containers {
		if container.Labels[labels.VervServiceLabel] != serviceName {
			continue
		}

		for _, port := range container.Ports {
			if port.PrivatePort != couchdb.DefaultContainerPort || port.Type != "tcp" || port.PublicPort == 0 || host == "" {
				continue
			}

			external := "http://" + net.JoinHostPort(host, strconv.Itoa(int(port.PublicPort)))

			resp.ExternalUrl = &external
			fauxton = external + "/_utils"

			break
		}
	}

	resp.FauxtonUrl = &fauxton

	s.setVpnCredentials(ctx, runtime, containers, serviceName, resp)

	return resp, nil
}

func (s *Service) ListDatabases(
	ctx context.Context, instanceName string,
) (*velez_api.ListCouchdbDatabases_Response, error) {
	client, err := s.newInstanceClient(ctx, instanceName)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	names, err := client.ListDatabases(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing couchdb databases")
	}

	dbs := make([]*velez_api.CouchdbDatabase, 0, len(names))
	for _, dbName := range names {
		info, infoErr := client.GetDatabaseInfo(ctx, dbName)
		if infoErr != nil {
			dbs = append(dbs, &velez_api.CouchdbDatabase{Name: dbName})

			continue
		}

		dbs = append(dbs, &velez_api.CouchdbDatabase{
			Name:          info.Name,
			DocCount:      info.DocCount,
			DiskSizeBytes: info.DiskSizeBytes,
		})
	}

	resp := &velez_api.ListCouchdbDatabases_Response{
		Databases: dbs,
		Total:     uint32(len(dbs)),
	}

	return resp, nil
}

func (s *Service) CreateDatabase(
	ctx context.Context, req *velez_api.CreateCouchdbDatabase_Request,
) (*velez_api.CreateCouchdbDatabase_Response, error) {
	if req == nil || req.GetInstanceName() == "" || req.GetName() == "" {
		return nil, rerrors.Wrap(user_errors.ErrCouchdbRequestRequired)
	}

	client, err := s.newInstanceClient(ctx, req.GetInstanceName())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	err = client.CreateDatabase(ctx, req.GetName())
	if err != nil {
		return nil, rerrors.Wrap(err, "error creating couchdb database")
	}

	if req.OwnerService != nil && req.GetOwnerService() != "" {
		serviceName := normalizeServiceName(req.GetInstanceName())

		err = s.storage.ServiceResources().UpsertResource(ctx, req.GetOwnerService(), serviceName, resourceTypeCouchdb)
		if err != nil {
			log.Ctx(ctx).Warn().Err(err).Msg("error binding couchdb owner service")
		}
	}

	return &velez_api.CreateCouchdbDatabase_Response{}, nil
}

func (s *Service) DeleteDatabase(
	ctx context.Context, req *velez_api.DeleteCouchdbDatabase_Request,
) (*velez_api.DeleteCouchdbDatabase_Response, error) {
	if req == nil || req.GetInstanceName() == "" || req.GetName() == "" {
		return nil, rerrors.Wrap(user_errors.ErrCouchdbRequestRequired)
	}

	client, err := s.newInstanceClient(ctx, req.GetInstanceName())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	err = client.DeleteDatabase(ctx, req.GetName())
	if err != nil {
		return nil, rerrors.Wrap(err, "error deleting couchdb database")
	}

	return &velez_api.DeleteCouchdbDatabase_Response{}, nil
}

func (s *Service) setVpnCredentials(
	ctx context.Context, runtime container_runtime.ContainerRuntime, containers []container.Summary,
	serviceName string, resp *velez_api.GetCouchdbInstanceCredentials_Response,
) {
	sidecarName := serviceName + "-" + patterns.TailscaleSidecarSuffix
	for _, container := range containers {
		if container.Labels[labels.VervServiceLabel] != serviceName || container.Labels[labels.Sidecar] != labelTrue {
			continue
		}

		isSidecar := false

		for _, name := range container.Names {
			if strings.TrimPrefix(name, "/") == sidecarName {
				isSidecar = true

				break
			}
		}

		if !isSidecar {
			continue
		}

		hostname := strings.ReplaceAll(sidecarName, "_", "-")

		info, found, inspectErr := runtime.Inspect(ctx, container.ID)
		if inspectErr != nil {
			log.Ctx(ctx).Warn().Err(inspectErr).Msg("error inspecting couchdb VPN sidecar")
		} else if found && info.Config != nil {
			for _, entry := range info.Config.Env {
				value, ok := strings.CutPrefix(entry, "TS_HOSTNAME=")
				if ok && value != "" {
					hostname = value

					break
				}
			}
		}

		nodes, listErr := s.vcnNodes.ListNodes(ctx)
		if listErr != nil {
			log.Ctx(ctx).Warn().Err(listErr).Msg("error listing VPN nodes for couchdb credentials")

			break
		}

		ip := couchdbVpnIpv4(nodes, hostname)
		if ip != "" {
			vpnUrl := "http://" + net.JoinHostPort(ip, strconv.Itoa(couchdb.DefaultContainerPort))
			vpnFauxtonUrl := vpnUrl + "/_utils"

			resp.VpnUrl = &vpnUrl
			resp.VpnFauxtonUrl = &vpnFauxtonUrl
		}

		break
	}
}

func (s *Service) newInstanceClient(ctx context.Context, instanceName string) (*couchdb.Client, error) {
	serviceName := normalizeServiceName(instanceName)
	bareName := strings.TrimPrefix(serviceName, labels.CouchdbNamePrefix)

	svc, err := s.vervServices.Get(ctx, domain.GetServiceReq{Name: serviceName})
	if err != nil {
		return nil, rerrors.Wrap(err, "error getting couchdb service")
	}

	row, err := s.storage.CouchdbInstances().GetCouchdbInstanceByServiceID(ctx, svc.ID)
	if err != nil {
		return nil, rerrors.Wrap(err, "error getting couchdb instance")
	}

	password, err := s.secrets.Get(ctx, domain.CouchdbAdminPasswordSecretRef(bareName))
	if err != nil {
		return nil, rerrors.Wrap(err, "error reading couchdb admin password")
	}

	runtime, err := s.runtime.Runtime(ctx, svc.Env)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	listReq := &velez_api.ListSmerds_Request{
		Environment: svc.Env,
		Label: map[string]string{
			labels.VervServiceLabel: serviceName,
		},
	}

	containers, err := runtime.ListContainers(ctx, listReq)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing couchdb containers")
	}

	containerId := ""

	for _, container := range containers {
		if container.Labels[labels.VervServiceLabel] != serviceName ||
			container.Labels[labels.CouchdbInstanceLabel] == "" ||
			container.Labels[labels.Sidecar] == labelTrue {
			continue
		}

		if containerId == "" || container.State == couchdbRunningState {
			containerId = container.ID
		}

		if container.State == couchdbRunningState {
			break
		}
	}

	if containerId == "" {
		return nil, rerrors.Wrap(user_errors.ErrNotFound, "couchdb container not found")
	}

	info, isFound, err := runtime.Inspect(ctx, containerId)
	if err != nil {
		return nil, rerrors.Wrap(err, "error inspecting couchdb container")
	}

	if !isFound {
		return nil, rerrors.Wrap(user_errors.ErrNotFound, "couchdb container not found")
	}

	baseURL, err := couchdb.BaseUrlFromInspect(runtime, info)
	if err != nil {
		return nil, rerrors.Wrap(err, "error resolving couchdb url")
	}

	return couchdb.NewClient(baseURL, row.AdminUsername, password), nil
}

func normalizeServiceName(name string) string {
	if strings.HasPrefix(name, labels.CouchdbNamePrefix) {
		return name
	}

	return labels.CouchdbNamePrefix + name
}

func couchdbVpnIpv4(nodes []domain.VcnNode, hostname string) string {
	for _, node := range nodes {
		if node.Name != hostname {
			continue
		}

		for _, address := range node.IpAddresses {
			ip := net.ParseIP(address)
			if ip != nil && ip.To4() != nil {
				return ip.To4().String()
			}
		}
	}

	return ""
}
