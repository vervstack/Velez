// Package clickhouseaas implements service.ClickhouseService for ClickHouse-as-a-Service.
package clickhouseaas

import (
	"context"
	"sort"
	"strings"
	"time"

	"go.redsock.ru/rerrors"
	"google.golang.org/protobuf/types/known/timestamppb"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/clickhouse"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/service/service_manager/provisioning"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
)

const (
	maxServices                 = 1000000
	clickhouseRunningState      = "running"
	clickhouseDatabaseOpTimeout = 45 * time.Second
)

type VcnNodes interface {
	ListNodes(ctx context.Context) ([]domain.VcnNode, error)
}

// Service is the label- and secret-backed ClickHouse AAS manager. It holds no in-memory state.
type Service struct {
	dataStorage  storage.Storage
	vervServices service.VervServicesService
	secrets      secrets.Store
	jobsEngine   jobs.Engine
	runtimes     container_runtime.RuntimeResolver
	vcnNodes     VcnNodes
	prov         service.ProvisioningService
}

func New(
	dataStorage storage.Storage,
	vervServices service.VervServicesService,
	secretsStore secrets.Store,
	jobsEngine jobs.Engine,
	runtimes container_runtime.RuntimeResolver,
	vcnNodes VcnNodes,
) *Service {
	return &Service{
		dataStorage:  dataStorage,
		vervServices: vervServices,
		secrets:      secretsStore,
		jobsEngine:   jobsEngine,
		runtimes:     runtimes,
		vcnNodes:     vcnNodes,
		prov:         provisioning.New(jobsEngine),
	}
}

func (s *Service) CreateInstance(
	ctx context.Context, req *velez_api.CreateClickhouseInstance_Request,
) (*velez_api.CreateClickhouseInstance_Response, error) {
	payload, err := buildCreateClickhousePayload(req)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	bare := payload.GetRequest().GetName()
	serviceName := labels.ClickhouseNamePrefix + bare

	_, err = s.jobsEngine.EnqueueReplacing(ctx, serviceName, jobs.CreateClickhouseInstanceAction, payload)
	if err != nil {
		return nil, rerrors.Wrap(err, "error enqueueing create_clickhouse_instance")
	}

	resp := &velez_api.CreateClickhouseInstance_Response{
		EntityId: serviceName,
		Action:   jobs.CreateClickhouseInstanceAction,
	}

	return resp, nil
}

func (s *Service) DropInstance(
	ctx context.Context, name string,
) (*velez_api.DropClickhouseInstance_Response, error) {
	_, serviceName, err := domain.NormalizeClickhouseName(name)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	environment := ""

	svc, getErr := s.vervServices.Get(ctx, domain.GetServiceReq{Name: serviceName})
	if getErr == nil {
		environment = svc.Env
	}

	payload := &velez_api.DropClickhouseInstanceTaskPayload{
		Name:        serviceName,
		Environment: environment,
	}

	_, err = s.jobsEngine.EnqueueReplacing(ctx, serviceName, jobs.DropClickhouseInstanceAction, payload)
	if err != nil {
		return nil, rerrors.Wrap(err, "error enqueueing drop_clickhouse_instance")
	}

	resp := &velez_api.DropClickhouseInstance_Response{
		EntityId: serviceName,
		Action:   jobs.DropClickhouseInstanceAction,
	}

	return resp, nil
}

func (s *Service) AddNode(
	ctx context.Context, req *velez_api.AddClickhouseNode_Request,
) (*velez_api.AddClickhouseNode_Response, error) {
	if req == nil {
		return nil, rerrors.Wrap(user_errors.ErrClickhouseRequestRequired)
	}

	bare, serviceName, err := domain.NormalizeClickhouseName(req.GetName())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	pendingOwner := bare
	if req.GetSourceAdminPassword() != "" {
		err = s.secrets.Put(ctx, domain.ClickhouseSourcePasswordSecretRef(pendingOwner), req.GetSourceAdminPassword())
		if err != nil {
			return nil, rerrors.Wrap(err, "store pending clickhouse source password")
		}
	} else {
		pendingOwner = ""
	}

	payload, err := buildAddClickhousePayload(req, pendingOwner)
	if err != nil {
		if pendingOwner != "" {
			_ = s.secrets.Delete(ctx, domain.ClickhouseSourcePasswordSecretRef(pendingOwner))
		}

		return nil, rerrors.Wrap(err)
	}

	_, err = s.jobsEngine.EnqueueReplacing(ctx, serviceName, jobs.AddClickhouseNodeAction, payload)
	if err != nil {
		if pendingOwner != "" {
			_ = s.secrets.Delete(ctx, domain.ClickhouseSourcePasswordSecretRef(pendingOwner))
		}

		return nil, rerrors.Wrap(err, "error enqueueing add_clickhouse_node")
	}

	resp := &velez_api.AddClickhouseNode_Response{
		EntityId: serviceName,
		Action:   jobs.AddClickhouseNodeAction,
	}

	return resp, nil
}

func (s *Service) ListInstances(ctx context.Context) (*velez_api.ListClickhouseInstances_Response, error) {
	refs, err := s.discoverNodes(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	servicesByName, err := s.servicesByName(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	instances := make([]*velez_api.ClickhouseInstance, 0, len(refs))
	for _, ref := range refs {
		svc, known := servicesByName[ref.serviceName]
		if !known {
			continue
		}

		inst := s.describeInstance(ref, svc)

		instances = append(instances, inst)
	}

	sort.Slice(instances, func(i, j int) bool {
		return instances[i].GetDisplayName() < instances[j].GetDisplayName()
	})

	tasks, err := s.prov.List(
		ctx, jobs.CreateClickhouseInstanceAction, jobs.DropClickhouseInstanceAction, jobs.AddClickhouseNodeAction,
	)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing clickhouse provisioning tasks")
	}

	resp := &velez_api.ListClickhouseInstances_Response{
		Instances:    instances,
		Total:        uint32(len(instances)),
		Provisioning: provisioningToPb(tasks),
	}

	return resp, nil
}

// LookupInstance returns a single ClickHouse instance by bare or full service name.
func (s *Service) LookupInstance(ctx context.Context, name string) (*velez_api.ClickhouseInstance, error) {
	_, serviceName, err := domain.NormalizeClickhouseName(name)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	list, err := s.ListInstances(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	for _, inst := range list.GetInstances() {
		if inst.GetName() == serviceName {
			return inst, nil
		}
	}

	return nil, rerrors.Wrap(user_errors.ErrClickhouseInstanceNotFound)
}

func buildCreateClickhousePayload(
	req *velez_api.CreateClickhouseInstance_Request,
) (*velez_api.CreateClickhouseInstanceTaskPayload, error) {
	if req == nil {
		return nil, rerrors.Wrap(user_errors.ErrClickhouseRequestRequired)
	}

	bare, _, err := domain.NormalizeClickhouseName(req.GetName())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	if req.Port != nil {
		err = user_errors.ValidatePublishedPort(req.IsPortPublished, req.Port)
		if err != nil {
			return nil, rerrors.Wrap(err)
		}
	}

	adminUser := strings.TrimSpace(req.GetAdminUsername())
	if adminUser == "" {
		adminUser = domain.ClickhouseAdminUserDefault
	}

	err = domain.ValidateClickhouseAdminUsername(adminUser)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	environment := req.GetEnvironment()
	adminUserCopy := adminUser
	reqCopy := &velez_api.CreateClickhouseInstance_Request{
		Name:            bare,
		Environment:     &environment,
		Box:             req.Box,
		AdminUsername:   &adminUserCopy,
		IsPortPublished: req.IsPortPublished,
		Port:            req.Port,
		OwnerService:    req.OwnerService,
	}

	return &velez_api.CreateClickhouseInstanceTaskPayload{Request: reqCopy}, nil
}

func buildAddClickhousePayload(
	req *velez_api.AddClickhouseNode_Request, pendingOwner string,
) (*velez_api.AddClickhouseNodeTaskPayload, error) {
	if req == nil {
		return nil, rerrors.Wrap(user_errors.ErrClickhouseRequestRequired)
	}

	bare, _, err := domain.NormalizeClickhouseName(req.GetName())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	role := strings.ToLower(strings.TrimSpace(req.GetRole()))
	if role == "" {
		role = domain.ClickhouseRoleReplica
	}

	if role != domain.ClickhouseRoleReplica && role != domain.ClickhouseRoleShard {
		return nil, rerrors.Wrap(user_errors.ErrClickhouseRoleInvalid)
	}

	targetName := strings.TrimSpace(req.GetTargetName())
	if targetName != "" {
		_, _, err = domain.NormalizeClickhouseName(targetName)
		if err != nil {
			return nil, rerrors.Wrap(err, "validate clickhouse target name")
		}
	} else if req.GetSourceHttpUrl() == "" {
		return nil, rerrors.Wrap(user_errors.ErrClickhouseTargetRequired)
	}

	if req.GetSourceHttpUrl() != "" {
		err = clickhouse.ValidateSourceHTTPURL(req.GetSourceHttpUrl())
		if err != nil {
			return nil, rerrors.Wrap(err)
		}
	}

	if req.Port != nil {
		err = user_errors.ValidatePublishedPort(req.IsPortPublished, req.Port)
		if err != nil {
			return nil, rerrors.Wrap(err)
		}
	}

	if targetName != "" {
		_, targetFull, normErr := domain.NormalizeClickhouseName(targetName)
		if normErr == nil && targetFull == labels.ClickhouseNamePrefix+bare {
			return nil, rerrors.Wrap(user_errors.ErrClickhouseSameNode)
		}
	}

	environment := req.GetEnvironment()
	roleCopy := role
	nameCopy := targetName
	reqCopy := &velez_api.AddClickhouseNode_Request{
		TargetName:          &nameCopy,
		Name:                bare,
		Role:                &roleCopy,
		Environment:         &environment,
		Box:                 req.Box,
		IsPortPublished:     req.IsPortPublished,
		Port:                req.Port,
		NativePort:          req.NativePort,
		InterserverPort:     req.InterserverPort,
		RaftPort:            req.RaftPort,
		ReachableHost:       req.ReachableHost,
		RaftReachableHost:   req.RaftReachableHost,
		SourceHttpUrl:       req.SourceHttpUrl,
		SourceAdminUsername: req.SourceAdminUsername,
		SourceAdminPassword: nil,
	}

	return &velez_api.AddClickhouseNodeTaskPayload{
		Request:            reqCopy,
		PendingSecretOwner: pendingOwner,
	}, nil
}

func provisioningToPb(tasks []domain.ProvisioningTask) []*velez_api.ProvisioningTask {
	out := make([]*velez_api.ProvisioningTask, 0, len(tasks))
	for _, task := range tasks {
		jobsPb := make([]*velez_api.ProvisioningTask_Job, 0, len(task.Jobs))
		for _, job := range task.Jobs {
			pbJob := &velez_api.ProvisioningTask_Job{Name: job.Name, Status: job.Status}

			jobsPb = append(jobsPb, pbJob)
		}

		item := &velez_api.ProvisioningTask{
			TaskId:    task.TaskId,
			EntityId:  task.EntityId,
			Action:    task.Action,
			Status:    task.Status,
			UpdatedAt: timestamppb.New(task.UpdatedAt),
			Jobs:      jobsPb,
		}

		if task.Error != "" {
			errCopy := task.Error

			item.Error = &errCopy
		}

		out = append(out, item)
	}

	return out
}
