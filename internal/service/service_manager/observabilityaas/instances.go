package observabilityaas

import (
	"context"
	"encoding/json"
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
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/jobs_queries"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/tasks_queries"
)

const (
	obsFailedTaskRetention = 5 * time.Minute
)

type obsInstanceRef struct {
	serviceName string
	bareName    string
	environment string
	status      string
	createdAt   time.Time
	exposedPort uint32
	summary     container.Summary
	runtime     container_runtime.ContainerRuntime
}

func (s *GrafanaService) ListInstances(
	ctx context.Context,
) (*velez_api.ListGrafanaInstances_Response, error) {
	refs, tasks, err := s.core.listInstancesAndProvisioning(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	instances := mapObsSlice(refs, func(ref obsInstanceRef) *velez_api.GrafanaInstance {
		return grafanaInstanceFromRef(ref, s.core.browserURLFor(ctx, ref))
	})

	out := &velez_api.ListGrafanaInstances_Response{
		Instances:    instances,
		Total:        uint32(len(instances)),
		Provisioning: tasks,
	}

	return out, nil
}

func (s *LokiService) ListInstances(
	ctx context.Context,
) (*velez_api.ListLokiInstances_Response, error) {
	refs, tasks, err := s.core.listInstancesAndProvisioning(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	instances := mapObsSlice(refs, lokiInstanceFromRef)
	out := &velez_api.ListLokiInstances_Response{
		Instances:    instances,
		Total:        uint32(len(instances)),
		Provisioning: tasks,
	}

	return out, nil
}

func (s *VictoriaMetricsService) ListInstances(
	ctx context.Context,
) (*velez_api.ListVictoriaMetricsInstances_Response, error) {
	refs, tasks, err := s.core.listInstancesAndProvisioning(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	instances := mapObsSlice(refs, victoriaMetricsInstanceFromRef)
	out := &velez_api.ListVictoriaMetricsInstances_Response{
		Instances:    instances,
		Total:        uint32(len(instances)),
		Provisioning: tasks,
	}

	return out, nil
}

func (s *TempoService) ListInstances(
	ctx context.Context,
) (*velez_api.ListTempoInstances_Response, error) {
	refs, tasks, err := s.core.listInstancesAndProvisioning(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	instances := mapObsSlice(refs, tempoInstanceFromRef)
	out := &velez_api.ListTempoInstances_Response{
		Instances:    instances,
		Total:        uint32(len(instances)),
		Provisioning: tasks,
	}

	return out, nil
}

func mapObsSlice[S, T any](in []S, conv func(S) *T) []*T {
	out := make([]*T, 0, len(in))
	for _, item := range in {
		out = append(out, conv(item))
	}

	return out
}

func isRootObsContainer(summary container.Summary, spec engineSpec) bool {
	serviceName := summary.Labels[labels.VervServiceLabel]

	return serviceName != "" &&
		strings.HasPrefix(serviceName, spec.prefix) &&
		summary.Labels[spec.markerLabel] != "" &&
		summary.Labels[labels.Sidecar] != labelTrue
}

func obsHostPort(summary container.Summary, privatePort uint16) uint32 {
	for _, port := range summary.Ports {
		if port.PrivatePort == privatePort && port.Type == protocolTCP && port.PublicPort != 0 {
			return uint32(port.PublicPort)
		}
	}

	return 0
}

func obsRefFromSummary(
	summary container.Summary, envName string, spec engineSpec, rt container_runtime.ContainerRuntime,
) obsInstanceRef {
	serviceName := summary.Labels[labels.VervServiceLabel]
	bare := strings.TrimPrefix(serviceName, spec.prefix)

	return obsInstanceRef{
		serviceName: serviceName,
		bareName:    bare,
		environment: envName,
		status:      summary.State,
		createdAt:   time.Unix(summary.Created, 0),
		exposedPort: obsHostPort(summary, uint16(spec.containerPort)),
		summary:     summary,
		runtime:     rt,
	}
}

func grafanaInstanceFromRef(ref obsInstanceRef, browserURL string) *velez_api.GrafanaInstance {
	out := &velez_api.GrafanaInstance{
		Name:        ref.serviceName,
		ServiceName: ref.serviceName,
		Port:        uint32(domain.GrafanaDefaultPort),
		Status:      ref.status,
		CreatedAt:   timestamppb.New(ref.createdAt),
		DisplayName: ref.bareName,
		BrowserUrl:  browserURL,
	}

	if ref.exposedPort != 0 {
		exposed := ref.exposedPort

		out.ExposedPort = &exposed
	}

	return out
}

func lokiInstanceFromRef(ref obsInstanceRef) *velez_api.LokiInstance {
	out := &velez_api.LokiInstance{
		Name:        ref.serviceName,
		ServiceName: ref.serviceName,
		Port:        uint32(domain.LokiDefaultPort),
		Status:      ref.status,
		CreatedAt:   timestamppb.New(ref.createdAt),
		DisplayName: ref.bareName,
	}

	if ref.exposedPort != 0 {
		exposed := ref.exposedPort

		out.ExposedPort = &exposed
	}

	return out
}

func victoriaMetricsInstanceFromRef(ref obsInstanceRef) *velez_api.VictoriaMetricsInstance {
	out := &velez_api.VictoriaMetricsInstance{
		Name:        ref.serviceName,
		ServiceName: ref.serviceName,
		Port:        uint32(domain.VictoriaMetricsDefaultPort),
		Status:      ref.status,
		CreatedAt:   timestamppb.New(ref.createdAt),
		DisplayName: ref.bareName,
	}

	if ref.exposedPort != 0 {
		exposed := ref.exposedPort

		out.ExposedPort = &exposed
	}

	return out
}

func tempoInstanceFromRef(ref obsInstanceRef) *velez_api.TempoInstance {
	out := &velez_api.TempoInstance{
		Name:        ref.serviceName,
		ServiceName: ref.serviceName,
		Port:        uint32(domain.TempoDefaultPort),
		Status:      ref.status,
		CreatedAt:   timestamppb.New(ref.createdAt),
		DisplayName: ref.bareName,
	}

	if ref.exposedPort != 0 {
		exposed := ref.exposedPort

		out.ExposedPort = &exposed
	}

	return out
}

func (c *backendCore) listInstancesAndProvisioning(
	ctx context.Context,
) ([]obsInstanceRef, []*velez_api.ProvisioningTask, error) {
	refs, err := c.listInstanceRefs(ctx)
	if err != nil {
		return nil, nil, rerrors.Wrap(err)
	}

	tasks, err := c.listProvisioning(ctx)
	if err != nil {
		return nil, nil, rerrors.Wrap(err)
	}

	return refs, tasks, nil
}

func (c *backendCore) listInstanceRefs(ctx context.Context) ([]obsInstanceRef, error) {
	if c.deps.RuntimeResolver == nil {
		return []obsInstanceRef{}, nil
	}

	baseByName := map[string]domain.ServiceBaseInfo{}
	envSet := map[string]struct{}{environments.DefaultEnvironmentName: {}}

	if c.deps.VervServices != nil {
		svcReq := domain.ListServicesReq{IncludeInternal: true, Paging: domain.Paging{Limit: maxServices}}

		services, err := c.deps.VervServices.List(ctx, svcReq)
		if err != nil {
			return nil, rerrors.Wrap(err, "error listing services")
		}

		for _, base := range services.Services {
			baseByName[base.Name] = base
			if base.Env != "" {
				envSet[base.Env] = struct{}{}
			}
		}
	}

	envNames := make([]string, 0, len(envSet))
	for envName := range envSet {
		envNames = append(envNames, envName)
	}

	sort.Strings(envNames)

	refs := make([]obsInstanceRef, 0)
	seenService := make(map[string]struct{})

	for _, envName := range envNames {
		rt, err := c.deps.RuntimeResolver.Runtime(ctx, envName)
		if err != nil {
			return nil, rerrors.Wrap(err, "error resolving container runtime")
		}

		listReq := &velez_api.ListSmerds_Request{}

		summaries, err := rt.ListContainers(ctx, listReq)
		if err != nil {
			return nil, rerrors.Wrap(err, "error listing observability containers")
		}

		for _, summary := range summaries {
			if !isRootObsContainer(summary, c.spec) {
				continue
			}

			serviceName := summary.Labels[labels.VervServiceLabel]
			if _, ok := seenService[serviceName]; ok {
				continue
			}

			seenService[serviceName] = struct{}{}

			refEnv := envName
			if base, ok := baseByName[serviceName]; ok && base.Env != "" {
				refEnv = base.Env
			}

			refs = append(refs, obsRefFromSummary(summary, refEnv, c.spec, rt))
		}
	}

	sort.Slice(refs, func(i, j int) bool { return refs[i].serviceName < refs[j].serviceName })

	return refs, nil
}

func (c *backendCore) findInstanceByServiceName(ctx context.Context, serviceName string) (obsInstanceRef, error) {
	refs, err := c.listInstanceRefs(ctx)
	if err != nil {
		return obsInstanceRef{}, rerrors.Wrap(err)
	}

	for _, ref := range refs {
		if ref.serviceName == serviceName {
			return ref, nil
		}
	}

	return obsInstanceRef{}, rerrors.Wrap(user_errors.ErrObservabilityInstanceNotFound)
}

func (c *backendCore) findInstance(ctx context.Context, name string) (obsInstanceRef, error) {
	serviceName, err := c.spec.serviceNameOf(name)
	if err != nil {
		return obsInstanceRef{}, rerrors.Wrap(err)
	}

	return c.findInstanceByServiceName(ctx, serviceName)
}

func (c *backendCore) createAction() string {
	switch c.spec.engine {
	case domain.ObservabilityEngineGrafana:
		return jobs.CreateGrafanaInstanceAction
	case domain.ObservabilityEngineLoki:
		return jobs.CreateLokiInstanceAction
	case domain.ObservabilityEngineVictoriaMetrics:
		return jobs.CreateVictoriaMetricsInstanceAction
	default:
		return jobs.CreateTempoInstanceAction
	}
}

func (c *backendCore) dropAction() string {
	switch c.spec.engine {
	case domain.ObservabilityEngineGrafana:
		return jobs.DropGrafanaInstanceAction
	case domain.ObservabilityEngineLoki:
		return jobs.DropLokiInstanceAction
	case domain.ObservabilityEngineVictoriaMetrics:
		return jobs.DropVictoriaMetricsInstanceAction
	default:
		return jobs.DropTempoInstanceAction
	}
}

func (c *backendCore) listProvisioning(ctx context.Context) ([]*velez_api.ProvisioningTask, error) {
	out := make([]*velez_api.ProvisioningTask, 0)
	if c.deps.JobsEngine == nil {
		return out, nil
	}

	createAction := c.createAction()
	dropAction := c.dropAction()
	actions := []string{createAction, dropAction}

	if c.spec.engine != domain.ObservabilityEngineGrafana {
		actions = append(actions, jobs.CreateGrafanaInstanceAction)
	}

	entries, err := c.deps.JobsEngine.ListProvisioning(ctx, actions, time.Now().Add(-obsFailedTaskRetention))
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing provisioning tasks")
	}

	seen := make(map[int64]struct{}, len(entries))

	for _, entry := range entries {
		id := entry.Task.ID
		if _, ok := seen[id]; ok {
			continue
		}

		if entry.Task.Action == createAction || entry.Task.Action == dropAction ||
			companionProvisioningMatches(entry, c.spec) {
			seen[id] = struct{}{}

			out = append(out, provisioningEntryToPb(entry))
		}
	}

	return out, nil
}

func companionProvisioningMatches(entry jobs.ProvisioningEntry, spec engineSpec) bool {
	if entry.Task.Action != jobs.CreateGrafanaInstanceAction {
		return false
	}

	if entry.Task.Status != tasks_queries.VelezTaskStatusPENDING &&
		entry.Task.Status != tasks_queries.VelezTaskStatusRUNNING {
		return false
	}

	if !entry.Task.Context.Valid || len(entry.Task.Context.RawMessage) == 0 {
		return false
	}

	p := &velez_api.CreateGrafanaInstanceTaskPayload{}

	err := json.Unmarshal(entry.Task.Context.RawMessage, p)
	if err != nil {
		return false
	}

	switch spec.engine {
	case domain.ObservabilityEngineLoki:
		if p.GetLokiServiceName() != "" {
			return true
		}

		return p.GetRequest().GetIncludeLoki()
	case domain.ObservabilityEngineVictoriaMetrics:
		if p.GetVmServiceName() != "" {
			return true
		}

		return p.GetRequest().GetIncludeVictoriaMetrics()
	case domain.ObservabilityEngineTempo:
		if p.GetTempoServiceName() != "" {
			return true
		}

		return p.GetRequest().GetIncludeTempo()
	default:
		return false
	}
}

func provisioningEntryToPb(entry jobs.ProvisioningEntry) *velez_api.ProvisioningTask {
	task := entry.Task
	jobStatuses := make([]*velez_api.ProvisioningTask_Job, 0, len(entry.Jobs))

	for _, job := range entry.Jobs {
		pbJob := &velez_api.ProvisioningTask_Job{
			Name:   job.Name,
			Status: toObsJobStatus(job.Status),
		}

		jobStatuses = append(jobStatuses, pbJob)
	}

	out := &velez_api.ProvisioningTask{
		TaskId:    task.ID,
		EntityId:  task.EntityID,
		Action:    task.Action,
		Status:    toObsTaskStatus(task.Status),
		UpdatedAt: timestamppb.New(task.UpdatedAt),
		Jobs:      jobStatuses,
	}

	if task.Error.Valid && task.Error.String != "" {
		msg := task.Error.String

		out.Error = &msg
	}

	return out
}

func toObsTaskStatus(status tasks_queries.VelezTaskStatus) velez_api.ProvisioningTask_Status {
	switch status {
	case tasks_queries.VelezTaskStatusPENDING:
		return velez_api.ProvisioningTask_PENDING
	case tasks_queries.VelezTaskStatusRUNNING:
		return velez_api.ProvisioningTask_RUNNING
	case tasks_queries.VelezTaskStatusDONE:
		return velez_api.ProvisioningTask_DONE
	case tasks_queries.VelezTaskStatusFAILED:
		return velez_api.ProvisioningTask_FAILED
	default:
		return velez_api.ProvisioningTask_STATUS_UNSPECIFIED
	}
}

func toObsJobStatus(status jobs_queries.VelezJobStatus) velez_api.ProvisioningTask_Status {
	switch status {
	case jobs_queries.VelezJobStatusRUNNING:
		return velez_api.ProvisioningTask_RUNNING
	case jobs_queries.VelezJobStatusDONE:
		return velez_api.ProvisioningTask_DONE
	case jobs_queries.VelezJobStatusFAILED:
		return velez_api.ProvisioningTask_FAILED
	default:
		return velez_api.ProvisioningTask_PENDING
	}
}
