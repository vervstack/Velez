package redisaas

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
	"go.redsock.ru/rerrors"
	"google.golang.org/protobuf/types/known/timestamppb"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage/environments"
)

type instanceRef struct {
	name        string
	bareName    string
	group       string
	role        string
	masterLabel string
	environment string
	status      string
	createdAt   time.Time
	exposedPort uint32
	summary     container.Summary
	runtime     container_runtime.ContainerRuntime
}

func isRootRedisContainer(s container.Summary) bool {
	serviceName := s.Labels[labels.VervServiceLabel]

	return serviceName != "" &&
		s.Labels[labels.RedisInstanceLabel] != "" &&
		s.Labels[labels.RedisSentinelLabel] == "" &&
		s.Labels[labels.Sidecar] != labelTrue
}

func isSentinelContainer(s container.Summary) bool {
	return s.Labels[labels.RedisSentinelLabel] != "" && s.Labels[labels.RedisInstanceLabel] == ""
}

func hostPort(s container.Summary, privatePort uint16) uint32 {
	for _, port := range s.Ports {
		if port.PrivatePort == privatePort && port.Type == "tcp" && port.PublicPort != 0 {
			return uint32(port.PublicPort)
		}
	}

	return 0
}

func newInstanceRef(s container.Summary, envName string, rt container_runtime.ContainerRuntime) instanceRef {
	serviceName := s.Labels[labels.VervServiceLabel]
	bare := strings.TrimPrefix(serviceName, labels.RedisNamePrefix)

	return instanceRef{
		name:        serviceName,
		bareName:    bare,
		group:       domain.RedisGroupFromLabels(s.Labels, bare),
		role:        domain.RedisRoleFromLabels(s.Labels),
		masterLabel: s.Labels[labels.RedisMasterLabel],
		environment: envName,
		status:      s.State,
		createdAt:   time.Unix(s.Created, 0),
		exposedPort: hostPort(s, domain.RedisDefaultPort),
		summary:     s,
		runtime:     rt,
	}
}

func listServiceBases(ctx context.Context, vervServices serviceBaseLister) (map[string]domain.ServiceBaseInfo, error) {
	svcReq := domain.ListServicesReq{IncludeInternal: true, Paging: domain.Paging{Limit: maxServices}}

	services, err := vervServices.List(ctx, svcReq)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing services")
	}

	out := make(map[string]domain.ServiceBaseInfo, len(services.Services))
	for _, base := range services.Services {
		out[base.Name] = base
	}

	return out, nil
}

type serviceBaseLister interface {
	List(ctx context.Context, req domain.ListServicesReq) (domain.ServiceList, error)
}

func (s *Service) ListInstances(ctx context.Context) (*velez_api.ListRedisInstances_Response, error) {
	refs, err := s.discoverInstances(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	sort.Slice(refs, func(i, j int) bool { return refs[i].name < refs[j].name })

	instances := make([]*velez_api.RedisInstance, 0, len(refs))
	for _, ref := range refs {
		instances = append(instances, refToPb(ref))
	}

	tasks, err := s.provisioning.List(
		ctx,
		jobs.CreateRedisInstanceAction,
		jobs.DropRedisInstanceAction,
		jobs.AddRedisNodeAction,
	)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing provisioning tasks")
	}

	resp := &velez_api.ListRedisInstances_Response{
		Instances:    instances,
		Total:        uint32(len(instances)),
		Provisioning: provisioningToPb(tasks),
	}

	return resp, nil
}

func (s *Service) discoverInstances(ctx context.Context) ([]instanceRef, error) {
	baseByName, err := listServiceBases(ctx, s.vervServices)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	envSet := map[string]struct{}{environments.DefaultEnvironmentName: {}}

	for _, base := range baseByName {
		if base.Env != "" {
			envSet[base.Env] = struct{}{}
		}
	}

	envNames := make([]string, 0, len(envSet))
	for envName := range envSet {
		envNames = append(envNames, envName)
	}

	sort.Strings(envNames)

	seen := make(map[string]struct{})
	refs := make([]instanceRef, 0)

	for _, envName := range envNames {
		envRefs, envErr := s.discoverEnvInstances(ctx, envName, baseByName, seen)
		if envErr != nil {
			return nil, rerrors.Wrap(envErr)
		}

		refs = append(refs, envRefs...)
	}

	return refs, nil
}

func (s *Service) discoverEnvInstances(
	ctx context.Context, envName string, baseByName map[string]domain.ServiceBaseInfo, seen map[string]struct{},
) ([]instanceRef, error) {
	rt, err := s.runtimes.Runtime(ctx, envName)
	if err != nil {
		return nil, rerrors.Wrap(err, "error resolving container runtime")
	}

	listReq := &velez_api.ListSmerds_Request{}

	summaries, err := rt.ListContainers(ctx, listReq)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing redis containers")
	}

	refs := make([]instanceRef, 0)

	for _, summary := range summaries {
		if !isRootRedisContainer(summary) {
			continue
		}

		if _, ok := seen[summary.ID]; ok {
			continue
		}

		seen[summary.ID] = struct{}{}

		refs = append(refs, s.buildInstanceRef(summary, envName, rt, baseByName))
	}

	return refs, nil
}

func (s *Service) buildInstanceRef(
	summary container.Summary, envName string, rt container_runtime.ContainerRuntime,
	baseByName map[string]domain.ServiceBaseInfo,
) instanceRef {
	refEnv := envName
	base, hasBase := baseByName[summary.Labels[labels.VervServiceLabel]]

	if hasBase && base.Env != "" {
		refEnv = base.Env
	}

	ref := newInstanceRef(summary, refEnv, rt)
	if hasBase && base.Status != "" {
		ref.status = base.Status
	}

	return ref
}

func (s *Service) findInstance(ctx context.Context, name string) (instanceRef, error) {
	serviceName, err := domain.RedisServiceName(name)
	if err != nil {
		return instanceRef{}, rerrors.Wrap(err)
	}

	refs, err := s.discoverInstances(ctx)
	if err != nil {
		return instanceRef{}, rerrors.Wrap(err)
	}

	for _, ref := range refs {
		if ref.name == serviceName {
			return ref, nil
		}
	}

	return instanceRef{}, rerrors.Wrap(user_errors.ErrRedisInstanceNotFound)
}

func (s *Service) findNodeService(ctx context.Context, name string) (instanceRef, string, error) {
	serviceName, err := domain.RedisServiceName(name)
	if err != nil {
		return instanceRef{}, "", rerrors.Wrap(err)
	}

	refs, err := s.discoverInstances(ctx)
	if err != nil {
		return instanceRef{}, "", rerrors.Wrap(err)
	}

	for _, ref := range refs {
		if ref.name == serviceName {
			return ref, ref.environment, nil
		}
	}

	svc, svcErr := s.storage.Services().GetByName(ctx, serviceName)
	if svcErr != nil {
		return instanceRef{}, "", rerrors.Wrap(user_errors.ErrRedisInstanceNotFound)
	}

	envName := svc.Env
	if envName == "" {
		envName = environments.DefaultEnvironmentName
	}

	return instanceRef{}, envName, nil
}

func (s *Service) groupContainers(
	ctx context.Context, rt container_runtime.ContainerRuntime, ref instanceRef,
) ([]instanceRef, []container.Summary, error) {
	groupReq := &velez_api.ListSmerds_Request{Label: map[string]string{labels.RedisGroupLabel: ref.group}}

	summaries, err := rt.ListContainers(ctx, groupReq)
	if err != nil {
		return nil, nil, rerrors.Wrap(err, "error listing redis group containers")
	}

	roots := make([]instanceRef, 0)
	foundSelf := false

	for _, summary := range summaries {
		if !isRootRedisContainer(summary) || summary.Labels[labels.RedisGroupLabel] != ref.group {
			continue
		}

		if summary.ID == ref.summary.ID {
			foundSelf = true
		}

		roots = append(roots, newInstanceRef(summary, ref.environment, rt))
	}

	if !foundSelf {
		roots = append(roots, ref)
	}

	sentinelReq := &velez_api.ListSmerds_Request{Label: map[string]string{labels.RedisSentinelLabel: ref.group}}

	sentinelSummaries, err := rt.ListContainers(ctx, sentinelReq)
	if err != nil {
		return nil, nil, rerrors.Wrap(err, "error listing redis sentinels")
	}

	sentinels := make([]container.Summary, 0, len(sentinelSummaries))
	for _, summary := range sentinelSummaries {
		if isSentinelContainer(summary) && summary.Labels[labels.RedisSentinelLabel] == ref.group {
			sentinels = append(sentinels, summary)
		}
	}

	sort.Slice(roots, func(i, j int) bool { return roots[i].name < roots[j].name })

	return roots, sentinels, nil
}

func refToPb(ref instanceRef) *velez_api.RedisInstance {
	out := &velez_api.RedisInstance{
		Name:           ref.name,
		Port:           domain.RedisDefaultPort,
		Environment:    ref.environment,
		Status:         ref.status,
		CreatedAt:      timestamppb.New(ref.createdAt),
		DisplayName:    ref.bareName,
		Role:           ref.role,
		Group:          ref.group,
		MasterEndpoint: ref.masterLabel,
	}

	if ref.exposedPort != 0 {
		exposed := ref.exposedPort

		out.ExposedPort = &exposed
	}

	return out
}

func provisioningToPb(tasks []domain.ProvisioningTask) []*velez_api.ProvisioningTask {
	out := make([]*velez_api.ProvisioningTask, 0, len(tasks))
	for _, task := range tasks {
		jobsList := make([]*velez_api.ProvisioningTask_Job, 0, len(task.Jobs))
		for _, job := range task.Jobs {
			pbJob := &velez_api.ProvisioningTask_Job{Name: job.Name, Status: job.Status}

			jobsList = append(jobsList, pbJob)
		}

		outTask := &velez_api.ProvisioningTask{
			TaskId:    task.TaskId,
			EntityId:  task.EntityId,
			Action:    task.Action,
			Status:    task.Status,
			UpdatedAt: timestamppb.New(task.UpdatedAt),
			Jobs:      jobsList,
		}
		if task.Error != "" {
			msg := task.Error

			outTask.Error = &msg
		}

		out = append(out, outTask)
	}

	return out
}
