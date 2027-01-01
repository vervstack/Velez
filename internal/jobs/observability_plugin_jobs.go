package jobs

import (
	"context"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
)

const (
	ApplyObservabilityConfigAction = "apply_observability_config"
	SetPgMetricsExporterAction     = "set_pg_metrics_exporter"

	applyObservabilityConfigJobName = "apply_observability_config"
	setPgMetricsExporterJobName     = "set_pg_metrics_exporter"
)

type applyObservabilityConfigHandler struct {
	run func(ctx context.Context, force bool) error
}

func NewApplyObservabilityConfigHandler(run func(ctx context.Context, force bool) error) TaskHandler {
	return &applyObservabilityConfigHandler{run: run}
}

func (h *applyObservabilityConfigHandler) Action() string { return ApplyObservabilityConfigAction }

func (h *applyObservabilityConfigHandler) NewContext() TaskContext {
	return &velez_api.ApplyObservabilityConfigTaskPayload{}
}

func (h *applyObservabilityConfigHandler) BuildJobs(taskCtx TaskContext) []NamedJob {
	p, ok := taskCtx.(*velez_api.ApplyObservabilityConfigTaskPayload)
	if !ok {
		panic("apply_observability_config: mismatched task context")
	}

	job := &applyObservabilityConfigJob{
		run:   h.run,
		force: p.GetForce(),
	}

	return []NamedJob{{Name: applyObservabilityConfigJobName, Job: job}}
}

type applyObservabilityConfigJob struct {
	run   func(ctx context.Context, force bool) error
	force bool
}

func (j *applyObservabilityConfigJob) Do(ctx context.Context) error {
	err := j.run(ctx, j.force)
	if err != nil {
		return rerrors.Wrap(err, "error applying observability config")
	}

	return nil
}

type setPgMetricsExporterHandler struct {
	run func(ctx context.Context, name string, enabled bool) error
}

func NewSetPgMetricsExporterHandler(run func(ctx context.Context, name string, enabled bool) error) TaskHandler {
	return &setPgMetricsExporterHandler{run: run}
}

func (h *setPgMetricsExporterHandler) Action() string { return SetPgMetricsExporterAction }

func (h *setPgMetricsExporterHandler) NewContext() TaskContext {
	return &velez_api.SetPgMetricsExporterTaskPayload{}
}

func (h *setPgMetricsExporterHandler) BuildJobs(taskCtx TaskContext) []NamedJob {
	p, ok := taskCtx.(*velez_api.SetPgMetricsExporterTaskPayload)
	if !ok {
		panic("set_pg_metrics_exporter: mismatched task context")
	}

	job := &setPgMetricsExporterJob{
		run:     h.run,
		name:    p.GetPostgresServiceName(),
		enabled: p.GetEnabled(),
	}

	return []NamedJob{{Name: setPgMetricsExporterJobName, Job: job}}
}

type setPgMetricsExporterJob struct {
	run     func(ctx context.Context, name string, enabled bool) error
	name    string
	enabled bool
}

func (j *setPgMetricsExporterJob) Do(ctx context.Context) error {
	err := j.run(ctx, j.name, j.enabled)
	if err != nil {
		return rerrors.Wrap(err, "error setting postgres metrics exporter")
	}

	return nil
}
