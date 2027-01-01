package jobs

import (
	"context"
	"net/http"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/ports"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
)

const (
	obsCompanionSkipBaseline = -1
)

type ensureObsGrafanaSecretJob struct {
	store    secrets.Store
	bareName string
}

type resolveObsPortsJob struct {
	manager     ports.PortManager
	payload     TaskContext
	spec        obsBackendSpec
	envName     string
	serviceName string
}

type deployObsBackendJob struct {
	deps           ObservabilityAASJobsDeps
	spec           obsBackendSpec
	serviceName    string
	bareName       string
	envName        string
	box            string
	publish        bool
	payload        TaskContext
	grafanaPayload *velez_api.CreateGrafanaInstanceTaskPayload
	baselines      map[string]int64
}

type waitObsBackendDeployJob struct {
	deps        ObservabilityAASJobsDeps
	spec        obsBackendSpec
	serviceName string
	envName     string
	payload     TaskContext
	baselines   map[string]int64
}

type bindObsOwnerJob struct {
	storage      storage.Storage
	ownerService string
	resourceName string
	resourceType string
}

type syncObsAddressesJob struct {
	addressBook service.AddressBook
	serviceName string
}

func (j *ensureObsGrafanaSecretJob) Do(ctx context.Context) error {
	err := ensureSecret(ctx, j.store, domain.GrafanaAdminPasswordSecretRef(j.bareName), func() (string, error) {
		return s3RandomHex(obsPasswordBytes)
	})
	if err != nil {
		return rerrors.Wrap(err, "error ensuring grafana admin secret")
	}

	return nil
}

func (j *resolveObsPortsJob) Do(ctx context.Context) error {
	r := obsRequestViewOf(j.payload)
	if r == nil {
		return rerrors.Wrap(user_errors.ErrObservabilityTaskPayloadInvalid)
	}

	if !obsRequestPublish(r, j.spec.defaultPublish) {
		return nil
	}

	if j.manager == nil {
		return rerrors.Wrap(user_errors.ErrObservabilityTaskPayloadInvalid, "port manager is required")
	}

	if obsReservationID(j.payload) == "" {
		obsSetReservationID(j.payload, uuid.NewString())
	}

	if existing := obsExposedPort(j.payload); existing != nil && *existing != 0 {
		return nil
	}

	holds := deployPortHolds{manager: j.manager}
	res := newPortReservation(j.envName, j.serviceName, obsReservationID(j.payload))

	held, err := holds.hold(ctx, res, r.GetPort())
	if err != nil {
		return rerrors.Wrap(err)
	}

	obsSetExposedPort(j.payload, &held)

	return nil
}

func (j *resolveObsPortsJob) Rollback(_ context.Context) error {
	if j.manager == nil || obsReservationID(j.payload) == "" {
		return nil
	}

	port := obsExposedPort(j.payload)
	if port == nil || *port == 0 {
		return nil
	}

	holds := deployPortHolds{manager: j.manager}
	res := newPortReservation(j.envName, j.serviceName, obsReservationID(j.payload))
	holds.release(res, *port)

	return nil
}

func (j *deployObsBackendJob) Do(ctx context.Context) error {
	if j.deps.VervServices == nil || j.deps.Storage == nil || j.deps.Engine == nil {
		return rerrors.Wrap(user_errors.ErrObservabilityTaskPayloadInvalid)
	}

	if j.payload == nil {
		alreadyServing, err := j.companionAlreadyServing(ctx)
		if err != nil {
			return rerrors.Wrap(err)
		}

		if alreadyServing {
			if j.baselines != nil {
				j.baselines[j.serviceName] = obsCompanionSkipBaseline
			}

			return nil
		}
	}

	hostPort := uint32(0)

	if j.payload != nil {
		if ptr := obsExposedPort(j.payload); ptr != nil {
			hostPort = *ptr
		}
	}

	params := obsDeployParams{
		serviceName: j.serviceName,
		bareName:    j.bareName,
		envName:     j.envName,
		box:         j.box,
		publish:     j.publish,
		hostPort:    hostPort,
		plain:       obsBackendPlain(j.spec),
	}

	if j.grafanaPayload != nil {
		env, plain, extraVols, err := buildGrafanaDeployExtras(ctx, j.deps, j.grafanaPayload, j.serviceName)
		if err != nil {
			return rerrors.Wrap(err)
		}

		params.env = env
		params.plain = plain
		params.extraVols = extraVols
	}

	descriptor, smerdReq, err := resolveObsBackendRequest(ctx, j.deps.Storage.ResourceBoxes(), j.spec, params)
	if err != nil {
		return rerrors.Wrap(err)
	}

	entityID := SmerdEntityID(j.envName, j.serviceName)

	err = j.recordBaseline(ctx, entityID)
	if err != nil {
		return rerrors.Wrap(err)
	}

	deploy := domain.CreateDeployReq{
		ServiceName:    j.serviceName,
		DisplayName:    j.bareName,
		VervDescriptor: &descriptor,
		LaunchSmerd: domain.LaunchSmerd{
			CreateSmerd_Request: smerdReq,
			PortReservationId:   obsReservationID(j.payload),
		},
	}

	err = j.deps.VervServices.CreateNewDeploy(ctx, deploy)
	if err != nil {
		return rerrors.Wrap(err, "error creating observability deploy")
	}

	return nil
}

func (j *deployObsBackendJob) Rollback(ctx context.Context) error {
	if j.payload == nil && j.baselines[j.serviceName] == obsCompanionSkipBaseline {
		return nil
	}

	if j.deps.VervServices == nil {
		return nil
	}

	removeReq := domain.RemoveServiceReq{
		Name:                 j.serviceName,
		DropRunningInstances: true,
		Environment:          j.envName,
	}

	err := j.deps.VervServices.Remove(ctx, removeReq)
	if err != nil {
		log.Ctx(ctx).Warn().Err(err).Str("service", j.serviceName).Msg("best-effort rollback of failed observability deploy")
	}

	return nil
}

func (j *deployObsBackendJob) recordBaseline(ctx context.Context, entityID string) error {
	if j.payload != nil {
		accessor := obsBaselineAccessorOf(j.payload)
		if accessor == nil {
			return rerrors.Wrap(user_errors.ErrObservabilityTaskPayloadInvalid)
		}

		err := recordDeployBaseline(ctx, j.deps.Engine, accessor, entityID)
		if err != nil {
			return rerrors.Wrap(err)
		}

		return nil
	}

	baseline, err := obsLatestSmerdTaskID(ctx, j.deps.Engine, entityID)
	if err != nil {
		return rerrors.Wrap(err)
	}

	if j.baselines != nil {
		j.baselines[j.serviceName] = baseline
	}

	return nil
}

func (j *deployObsBackendJob) companionAlreadyServing(ctx context.Context) (bool, error) {
	if j.deps.RuntimeResolver == nil {
		return false, nil
	}

	rt, err := j.deps.RuntimeResolver.Runtime(ctx, j.envName)
	if err != nil {
		return false, rerrors.Wrap(err, "error resolving container runtime")
	}

	client := &http.Client{Timeout: obsHTTPClientTimeout}
	serving := obsContainerReadyOnce(ctx, client, rt, j.spec, j.serviceName)

	return serving, nil
}

func (j *waitObsBackendDeployJob) Do(ctx context.Context) error {
	if j.deps.Engine == nil || j.deps.RuntimeResolver == nil {
		return rerrors.Wrap(user_errors.ErrObservabilityTaskPayloadInvalid)
	}

	rt, err := j.deps.RuntimeResolver.Runtime(ctx, j.envName)
	if err != nil {
		return rerrors.Wrap(err, "error resolving container runtime")
	}

	if j.payload != nil {
		err = j.waitSmerdWithTimeout(ctx, obsPayloadBaselineID(j.payload))
		if err != nil {
			return rerrors.Wrap(err)
		}
	} else {
		err = j.waitCompanion(ctx)
		if err != nil {
			return rerrors.Wrap(err)
		}
	}

	err = waitForObsHTTPReady(ctx, rt, j.spec, j.serviceName)
	if err != nil {
		return rerrors.Wrap(err, "error waiting for backend http readiness")
	}

	return nil
}

func (j *waitObsBackendDeployJob) waitSmerdWithTimeout(ctx context.Context, baseline int64) error {
	watchCtx, cancel := context.WithTimeout(ctx, obsDeployWaitTimeout)
	defer cancel()

	entityID := SmerdEntityID(j.envName, j.serviceName)

	err := waitForCreateSmerd(watchCtx, j.deps.Engine, entityID, baseline)
	if err != nil {
		return rerrors.Wrapf(err, "error waiting for %s to deploy", j.serviceName)
	}

	return nil
}

func (j *waitObsBackendDeployJob) waitCompanion(ctx context.Context) error {
	entityID := SmerdEntityID(j.envName, j.serviceName)

	if j.baselines != nil {
		if baseline, ok := j.baselines[j.serviceName]; ok {
			if baseline == obsCompanionSkipBaseline {
				return nil
			}

			return j.waitSmerdWithTimeout(ctx, baseline)
		}
	}

	rt, err := j.deps.RuntimeResolver.Runtime(ctx, j.envName)
	if err != nil {
		return rerrors.Wrap(err, "error resolving container runtime")
	}

	client := &http.Client{Timeout: obsHTTPClientTimeout}
	if obsContainerReadyOnce(ctx, client, rt, j.spec, j.serviceName) {
		return nil
	}

	latestID, err := obsLatestSmerdTaskID(ctx, j.deps.Engine, entityID)
	if err != nil {
		return rerrors.Wrap(err)
	}

	if latestID > 0 {
		return j.waitSmerdWithTimeout(ctx, latestID-1)
	}

	return nil
}

func (j *bindObsOwnerJob) Do(ctx context.Context) error {
	if j.storage == nil {
		return rerrors.Wrap(user_errors.ErrObservabilityTaskPayloadInvalid)
	}

	err := j.storage.ServiceResources().UpsertResource(
		ctx, j.ownerService, j.resourceName, j.resourceType,
	)
	if err != nil {
		return rerrors.Wrap(err, "error binding owner service to observability resource")
	}

	return nil
}

func (j *syncObsAddressesJob) Do(ctx context.Context) error {
	if j.addressBook == nil {
		return nil
	}

	err := j.addressBook.Sync(ctx, j.serviceName)
	if err != nil {
		log.Ctx(ctx).Warn().Err(err).Str("service", j.serviceName).Msg("error syncing observability service addresses")
	}

	return nil
}

func obsPayloadBaselineID(p TaskContext) int64 {
	accessor := obsBaselineAccessorOf(p)
	if accessor == nil {
		return 0
	}

	return accessor.GetDeployBaselineTaskId()
}

func obsLatestSmerdTaskID(ctx context.Context, engine Engine, entityID string) (int64, error) {
	latest, err := engine.Latest(ctx, entityID, CreateSmerdAction)
	if err != nil {
		return 0, rerrors.Wrap(err, "error reading latest create_smerd task")
	}

	if !latest.Valid {
		return 0, nil
	}

	return latest.V.ID, nil
}
