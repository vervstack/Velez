package observabilityaas

import (
	"context"
	"strings"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage/environments"
)

func (s *GrafanaService) DropInstance(
	ctx context.Context, name string,
) (*velez_api.DropGrafanaInstance_Response, error) {
	entityID, err := s.core.enqueueDrop(ctx, name, jobs.DropGrafanaInstanceAction, func(svc, env string) any {
		return &velez_api.DropGrafanaInstanceTaskPayload{Name: svc, Environment: env}
	})
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	out := &velez_api.DropGrafanaInstance_Response{EntityId: entityID, Action: jobs.DropGrafanaInstanceAction}

	return out, nil
}

func (s *LokiService) DropInstance(
	ctx context.Context, name string,
) (*velez_api.DropLokiInstance_Response, error) {
	entityID, err := s.core.enqueueDrop(ctx, name, jobs.DropLokiInstanceAction, func(svc, env string) any {
		return &velez_api.DropLokiInstanceTaskPayload{Name: svc, Environment: env}
	})
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	out := &velez_api.DropLokiInstance_Response{EntityId: entityID, Action: jobs.DropLokiInstanceAction}

	return out, nil
}

func (s *VictoriaMetricsService) DropInstance(
	ctx context.Context, name string,
) (*velez_api.DropVictoriaMetricsInstance_Response, error) {
	entityID, err := s.core.enqueueDrop(ctx, name, jobs.DropVictoriaMetricsInstanceAction, func(svc, env string) any {
		return &velez_api.DropVictoriaMetricsInstanceTaskPayload{Name: svc, Environment: env}
	})
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	out := &velez_api.DropVictoriaMetricsInstance_Response{
		EntityId: entityID,
		Action:   jobs.DropVictoriaMetricsInstanceAction,
	}

	return out, nil
}

func (s *TempoService) DropInstance(
	ctx context.Context, name string,
) (*velez_api.DropTempoInstance_Response, error) {
	entityID, err := s.core.enqueueDrop(ctx, name, jobs.DropTempoInstanceAction, func(svc, env string) any {
		return &velez_api.DropTempoInstanceTaskPayload{Name: svc, Environment: env}
	})
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	out := &velez_api.DropTempoInstance_Response{EntityId: entityID, Action: jobs.DropTempoInstanceAction}

	return out, nil
}

func (c *backendCore) enqueueDrop(
	ctx context.Context, name, action string, buildPayload func(serviceName, envName string) any,
) (string, error) {
	serviceName, envName, err := c.resolveDropTarget(ctx, name)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	err = c.enqueueTask(ctx, serviceName, action, buildPayload(serviceName, envName))
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	return serviceName, nil
}

func (c *backendCore) resolveDropTarget(ctx context.Context, name string) (string, string, error) {
	if strings.TrimSpace(name) == "" {
		return "", "", rerrors.Wrap(user_errors.ErrObservabilityInstanceRequestRequired)
	}

	serviceName, err := c.spec.serviceNameOf(name)
	if err != nil {
		return "", "", rerrors.Wrap(err)
	}

	ref, findErr := c.findInstanceByServiceName(ctx, serviceName)
	if findErr == nil {
		return serviceName, ref.environment, nil
	}

	envName, ok := c.storedServiceEnv(ctx, serviceName)
	if ok {
		return serviceName, envName, nil
	}

	return "", "", rerrors.Wrap(user_errors.ErrObservabilityInstanceNotFound)
}

func (c *backendCore) storedServiceEnv(ctx context.Context, serviceName string) (string, bool) {
	if c.deps.Storage == nil {
		return "", false
	}

	svc, err := c.deps.Storage.Services().GetByName(ctx, serviceName)
	if err != nil || svc.Name == "" {
		return "", false
	}

	envName := svc.Env
	if envName == "" {
		envName = environments.DefaultEnvironmentName
	}

	return envName, true
}
