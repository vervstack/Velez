package jobs

import (
	"context"
	"strconv"
	"time"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/service/dindsupport"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/deployments_queries"
)

const (
	IssueDindCertificateAction  = "issue_dind_certificate"
	UpdateDindPortsAction       = "update_dind_ports"
	SetDindSocketExposureAction = "set_dind_socket_exposure"
	dindReconfigureWaitTimeout  = 180 * time.Second
	dindReconfigurePollInterval = 2 * time.Second
)

type dindReconfigureHandler struct {
	action      string
	dataStorage storage.Storage
	secrets     secrets.Store
	services    service.VervServicesService
	runtimes    container_runtime.RuntimeResolver
}

func NewIssueDindCertificateHandler(
	d storage.Storage, s secrets.Store, v service.VervServicesService, r container_runtime.RuntimeResolver,
) TaskHandler {
	return &dindReconfigureHandler{IssueDindCertificateAction, d, s, v, r}
}
func NewUpdateDindPortsHandler(
	d storage.Storage, s secrets.Store, v service.VervServicesService, r container_runtime.RuntimeResolver,
) TaskHandler {
	return &dindReconfigureHandler{UpdateDindPortsAction, d, s, v, r}
}
func NewSetDindSocketExposureHandler(
	d storage.Storage, s secrets.Store, v service.VervServicesService, r container_runtime.RuntimeResolver,
) TaskHandler {
	return &dindReconfigureHandler{SetDindSocketExposureAction, d, s, v, r}
}
func (h *dindReconfigureHandler) Action() string { return h.action }
func (h *dindReconfigureHandler) NewContext() TaskContext {
	switch h.action {
	case IssueDindCertificateAction:
		return &velez_api.IssueDindCertificateTaskPayload{}
	case UpdateDindPortsAction:
		return &velez_api.UpdateDindPortsTaskPayload{}
	case SetDindSocketExposureAction:
		return &velez_api.SetDindSocketExposureTaskPayload{}
	default:
		panic("unknown dind reconfiguration action")
	}
}
func (h *dindReconfigureHandler) BuildJobs(taskCtx TaskContext) []NamedJob {
	var (
		name  string
		issue *velez_api.IssueDindCertificateTaskPayload
	)

	switch h.action {
	case IssueDindCertificateAction:
		p, ok := taskCtx.(*velez_api.IssueDindCertificateTaskPayload)
		if !ok {
			panic("issue_dind_certificate: mismatched TaskContext type")
		}

		name = p.GetName()
		issue = p
	case UpdateDindPortsAction:
		p, ok := taskCtx.(*velez_api.UpdateDindPortsTaskPayload)
		if !ok {
			panic("update_dind_ports: mismatched TaskContext type")
		}

		name = p.GetName()
	case SetDindSocketExposureAction:
		p, ok := taskCtx.(*velez_api.SetDindSocketExposureTaskPayload)
		if !ok {
			panic("set_dind_socket_exposure: mismatched TaskContext type")
		}

		name = p.GetName()
	default:
		panic("unknown dind reconfiguration action")
	}

	result := []NamedJob{}
	if h.action == IssueDindCertificateAction {
		result = append(result, NamedJob{Name: "issue_dind_pki", Job: &issueDindPKIJob{secrets: h.secrets, payload: issue}})
	}

	return append(result,
		NamedJob{Name: "request_dind_upgrade", Job: &requestDindUpgradeJob{
			services: h.services, secrets: h.secrets, runtimes: h.runtimes, payload: taskCtx,
		}},
		NamedJob{Name: "wait_dind_upgrade", Job: &waitDindUpgradeJob{dataStorage: h.dataStorage, name: name}},
	)
}

type issueDindPKIJob struct {
	secrets secrets.Store
	payload *velez_api.IssueDindCertificateTaskPayload
}

func (j *issueDindPKIJob) Do(ctx context.Context) error {
	_, err := dindsupport.PutOrLoadPKI(ctx, j.secrets, j.payload.GetName(), j.payload.GetDnsNames(), true)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

type dindTargetExposure struct {
	exposed    bool
	socketPort uint32
	ranges     []*velez_api.DindPortRange
}

func currentDindExposure(
	ctx context.Context, runtimes container_runtime.RuntimeResolver, env, name string,
) (bool, uint32, []*velez_api.DindPortRange, error) {
	rt, err := runtimes.Runtime(ctx, env)
	if err != nil {
		return false, 0, nil, rerrors.Wrap(err)
	}

	info, found, err := rt.Inspect(ctx, name)
	if err != nil {
		return false, 0, nil, rerrors.Wrap(err)
	}

	if !found {
		return false, 0, nil, rerrors.Wrap(user_errors.ErrDindNotFound)
	}

	if info.Config == nil {
		return false, 0, nil, nil
	}

	exposed, port, ranges := domain.ParseDindExposureLabels(info.Config.Labels)

	return exposed, port, ranges, nil
}
func buildDindUpgradeReq(name string, target dindTargetExposure) *domain.UpgradeDeployReq {
	ports, _ := domain.BuildDindPublishedPorts(target.ranges, target.exposed, target.socketPort)
	if ports == nil {
		ports = []*velez_api.Port{}
	}

	overrides := map[string]string{
		labels.DindSocketExposedLabel:  strconv.FormatBool(target.exposed),
		labels.DindSocketHostPortLabel: "",
		labels.DindPortRangesLabel:     domain.FormatDindPortRanges(target.ranges),
	}
	req := &domain.UpgradeDeployReq{
		ServiceName: name, PortsOverride: ports, ClearCommand: !target.exposed, LabelOverrides: overrides,
	}

	if target.exposed {
		overrides[labels.DindSocketHostPortLabel] = strconv.FormatUint(uint64(target.socketPort), 10)

		cmd := domain.DindMTLSDaemonCommand

		req.CommandOverride = &cmd

		volume := &velez_api.Volume{VolumeName: domain.DindCertsVolumeName(name), ContainerPath: "/etc/docker/certs"}

		req.ExtraVolumes = []*velez_api.Volume{volume}
	}

	return req
}

type requestDindUpgradeJob struct {
	services service.VervServicesService
	secrets  secrets.Store
	runtimes container_runtime.RuntimeResolver
	payload  TaskContext
}

func (j *requestDindUpgradeJob) Do(ctx context.Context) error {
	name, env, target, err := j.target(ctx)
	if err != nil {
		return rerrors.Wrap(err)
	}

	if target.exposed {
		_, err = dindsupport.PutOrLoadPKI(ctx, j.secrets, name, nil, false)
		if err != nil {
			return rerrors.Wrap(err)
		}

		rt, runtimeErr := j.runtimes.Runtime(ctx, env)
		if runtimeErr != nil {
			return rerrors.Wrap(runtimeErr)
		}

		err = dindsupport.MaterializeCertsVolume(ctx, rt, j.secrets, name)
		if err != nil {
			return rerrors.Wrap(err)
		}
	}

	req := buildDindUpgradeReq(name, target)

	err = j.services.UpgradeDeploy(ctx, *req)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func (j *requestDindUpgradeJob) target(ctx context.Context) (string, string, dindTargetExposure, error) {
	var name, env string

	switch p := j.payload.(type) {
	case *velez_api.IssueDindCertificateTaskPayload:
		name, env = p.GetName(), p.GetEnvironment()
	case *velez_api.UpdateDindPortsTaskPayload:
		name, env = p.GetName(), p.GetEnvironment()
	case *velez_api.SetDindSocketExposureTaskPayload:
		name, env = p.GetName(), p.GetEnvironment()
	default:
		panic("dind upgrade: mismatched TaskContext type")
	}

	exposed, port, ranges, err := currentDindExposure(ctx, j.runtimes, env, name)
	if err != nil {
		return "", "", dindTargetExposure{}, rerrors.Wrap(err)
	}

	target := dindTargetExposure{exposed: exposed, socketPort: port, ranges: ranges}

	switch p := j.payload.(type) {
	case *velez_api.IssueDindCertificateTaskPayload:
		target.exposed = p.GetEnableSocketExposure() || exposed
		if p.GetSocketHostPort() != 0 {
			target.socketPort = p.GetSocketHostPort()
		}
	case *velez_api.UpdateDindPortsTaskPayload:
		target.ranges = p.GetPortRanges()
	case *velez_api.SetDindSocketExposureTaskPayload:
		target.exposed, target.socketPort = p.GetExposeSocket(), p.GetSocketHostPort()
	}

	_, reason := domain.BuildDindPublishedPorts(target.ranges, target.exposed, target.socketPort)
	if reason != "" {
		return "", "", dindTargetExposure{}, rerrors.Wrap(user_errors.New(reason))
	}

	return name, env, target, nil
}

type waitDindUpgradeJob struct {
	dataStorage storage.Storage
	name        string
}

func (j *waitDindUpgradeJob) Do(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, dindReconfigureWaitTimeout)
	defer cancel()

	ticker := time.NewTicker(dindReconfigurePollInterval)

	defer ticker.Stop()

	for {
		done, err := j.check(ctx)
		if err != nil {
			return rerrors.Wrap(err)
		}

		if done {
			return nil
		}

		select {
		case <-ctx.Done():
			return rerrors.Wrap(ctx.Err(), "timed out waiting for dind upgrade deployment")
		case <-ticker.C:
		}
	}
}
func (j *waitDindUpgradeJob) check(ctx context.Context) (bool, error) {
	req := domain.ListDeploymentsReq{ServiceName: j.name}

	deps, err := j.dataStorage.Deployments().List(ctx, req)
	if err != nil {
		return false, rerrors.Wrap(err)
	}

	var latest *domain.Deployment

	for i := range deps {
		if latest == nil || deps[i].Id > latest.Id {
			latest = &deps[i]
		}
	}

	if latest == nil {
		return false, nil
	}

	if latest.Status == deployments_queries.VelezDeploymentStatusFAILED {
		return false, rerrors.Wrap(user_errors.ErrTaskFailed)
	}

	return latest.Status == deployments_queries.VelezDeploymentStatusRUNNING, nil
}
