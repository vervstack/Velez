package jobs

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
)

func Test_ApplyObservabilityConfigHandler_RoundTripAndForce(t *testing.T) {
	t.Parallel()

	for _, force := range []bool{true, false} {
		orig := &velez_api.ApplyObservabilityConfigTaskPayload{Force: force}
		raw, err := json.Marshal(orig)
		require.NoError(t, err)

		handler := NewApplyObservabilityConfigHandler(func(_ context.Context, got bool) error {
			require.Equal(t, force, got)

			return nil
		})
		require.Equal(t, ApplyObservabilityConfigAction, handler.Action())

		restored := handler.NewContext()
		require.NoError(t, json.Unmarshal(raw, restored))

		named := handler.BuildJobs(restored)
		require.Len(t, named, 1)
		require.NoError(t, named[0].Job.Do(t.Context()))
	}

	require.Panics(t, func() {
		h := NewApplyObservabilityConfigHandler(func(context.Context, bool) error { return nil })
		h.BuildJobs(&velez_api.SetPgMetricsExporterTaskPayload{})
	})

	boom := rerrors.Wrap(context.DeadlineExceeded, "boom")
	failing := NewApplyObservabilityConfigHandler(func(context.Context, bool) error { return boom })
	jobsList := failing.BuildJobs(&velez_api.ApplyObservabilityConfigTaskPayload{Force: true})
	require.ErrorIs(t, jobsList[0].Job.Do(t.Context()), context.DeadlineExceeded)
}

func Test_SetPgMetricsExporterHandler_RoundTripAndPayload(t *testing.T) {
	t.Parallel()

	orig := &velez_api.SetPgMetricsExporterTaskPayload{PostgresServiceName: "pgaas_main", Enabled: true}
	raw, err := json.Marshal(orig)
	require.NoError(t, err)

	called := false
	handler := NewSetPgMetricsExporterHandler(func(_ context.Context, name string, enabled bool) error {
		called = true

		require.Equal(t, "pgaas_main", name)
		require.True(t, enabled)

		return nil
	})
	require.Equal(t, SetPgMetricsExporterAction, handler.Action())

	restored := handler.NewContext()
	require.NoError(t, json.Unmarshal(raw, restored))

	jobsList := handler.BuildJobs(restored)
	require.Len(t, jobsList, 1)
	require.NoError(t, jobsList[0].Job.Do(t.Context()))
	require.True(t, called)

	require.Panics(t, func() {
		handler.BuildJobs(&velez_api.ApplyObservabilityConfigTaskPayload{})
	})

	boom := rerrors.Wrap(context.Canceled, "fail")
	failing := NewSetPgMetricsExporterHandler(func(context.Context, string, bool) error { return boom })
	failedJobs := failing.BuildJobs(restored)
	require.ErrorIs(t, failedJobs[0].Job.Do(t.Context()), context.Canceled)
}
