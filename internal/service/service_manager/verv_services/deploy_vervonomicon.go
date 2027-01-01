package verv_services

import (
	"context"
	"errors"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

// CreateDeployFromVervonomicon reads the .verv/ descriptor baked into
// req.Image, merges the req.Environment overlay, resolves it into a
// CreateSmerd.Request and proceeds exactly as CreateNewDeploy does from
// there - per docs/features/vervonomicon.md, only the primary app container
// is resolved here; ingress is a later wave's concern.
//
// resources[] redis and clickhouse entries are auto-provisioned and bound to
// smerdRequest.Env before CreateNewDeploy per
// docs/product-rules/resources-provisioning.md; other resource types are
// reconciled and logged only.
func (v *VervServicesServiceImpl) CreateDeployFromVervonomicon(
	ctx context.Context, req domain.CreateDeployFromVervonomiconReq,
) error {
	descriptor, _, err := v.readVervonomicon(ctx, req.ServiceName, req.Image, req.Environment)
	if err != nil {
		if errors.Is(err, user_errors.ErrVervonomiconDescriptorNotFound) {
			return rerrors.Wrap(user_errors.ErrNoVervonomiconDescriptor)
		}

		return rerrors.Wrap(err, "error reading vervonomicon descriptor")
	}

	resourceDecisions, err := v.reconcileResources(ctx, req.ServiceName, descriptor.Resources)
	if err != nil {
		return rerrors.Wrap(err, "error reconciling vervonomicon resources")
	}

	logResourceDecisions(req.ServiceName, resourceDecisions)

	resolver := vervonomicon.NewBoxResolver(v.boxes())

	smerdRequest, err := resolver.ResolveRequest(ctx, descriptor, req.Environment, req.Image)
	if err != nil {
		return rerrors.Wrap(err, "error resolving vervonomicon deployment request")
	}

	err = v.provisionDeclarativeResources(ctx, req, descriptor, smerdRequest)
	if err != nil {
		return rerrors.Wrap(err, "error provisioning vervonomicon resources")
	}

	crons := vervonomicon.ResolveCrons(descriptor, req.ServiceName, req.Environment)
	if len(crons) > 0 && v.cronJobs == nil {
		return rerrors.Wrap(user_errors.New("cron service is unavailable"))
	}

	deployReq := domain.CreateDeployReq{
		ServiceName:    req.ServiceName,
		VervDescriptor: &descriptor,
		LaunchSmerd: domain.LaunchSmerd{
			CreateSmerd_Request: smerdRequest,
		},
	}

	err = v.CreateNewDeploy(ctx, deployReq)
	if err != nil {
		return rerrors.Wrap(err, "error creating vervonomicon deploy")
	}

	for _, cron := range crons {
		err = v.cronJobs.Upsert(ctx, cron)
		if err != nil {
			return rerrors.Wrap(err, "error updating vervonomicon cron")
		}
	}

	return nil
}

// logResourceDecisions surfaces every resources.yaml entry's reconciliation
// outcome at deploy time. Unsupported must_provision entries are logged as
// warnings and never block deploy; redis/clickhouse provisioning outcomes are
// logged by provisionDeclarativeResources.
func logResourceDecisions(serviceName string, decisions []domain.ResourceReconciliation) {
	for _, decision := range decisions {
		isAutoProvisioned := decision.Type == domain.RedisResourceType ||
			decision.Type == domain.ClickhouseDescriptorName

		if decision.Status == domain.ResourceMustProvision && !isAutoProvisioned {
			logResourceDecision(log.Warn(), serviceName, decision)

			continue
		}

		logResourceDecision(log.Info(), serviceName, decision)
	}
}

func logResourceDecision(event *zerolog.Event, serviceName string, decision domain.ResourceReconciliation) {
	event.
		Str("service_name", serviceName).
		Str("resource_name", decision.Name).
		Str("resource_type", decision.Type).
		Str("status", string(decision.Status)).
		Msg("vervonomicon resource reconciliation decision")
}
