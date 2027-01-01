package observability

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

const (
	pingTimeoutSeconds = 5
	maxPingBodyBytes   = 1024
)

// PingTarget probes a Grafana/Loki/VictoriaMetrics/Tempo endpoint and reports inline status.
func (p *Plugin) PingTarget(
	ctx context.Context, req *velez_api.PingObservabilityTarget_Request,
) (*velez_api.PingObservabilityTarget_Response, error) {
	base := strings.TrimSpace(req.GetUrl())
	if base == "" {
		return nil, rerrors.Wrap(user_errors.ErrObservabilityInvalidPingURL)
	}

	if !strings.HasPrefix(base, httpSchemePrefix) && !strings.HasPrefix(base, "https://") {
		base = httpSchemePrefix + base
	}

	u, err := url.Parse(base)
	if err != nil || u.Host == "" || (u.Scheme != schemeHTTP && u.Scheme != schemeHTTPS) {
		return nil, rerrors.Wrap(user_errors.ErrObservabilityInvalidPingURL)
	}

	checkedURL := pingHealthURL(u, req.GetKind())

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, checkedURL, nil)
	if err != nil {
		return nil, rerrors.Wrap(user_errors.ErrObservabilityInvalidPingURL, err.Error())
	}

	client := &http.Client{Timeout: pingTimeoutSeconds * time.Second}

	resp, err := client.Do(httpReq)
	if err != nil {
		return &velez_api.PingObservabilityTarget_Response{
			Ok:         false,
			CheckedUrl: checkedURL,
			Message:    "request failed: " + err.Error(),
		}, nil
	}

	defer func() { _ = resp.Body.Close() }()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxPingBodyBytes))
	ok := resp.StatusCode >= http.StatusOK && resp.StatusCode < http.StatusMultipleChoices

	msg := resp.Status + " (" + strings.TrimSpace(string(body)) + ")"

	return &velez_api.PingObservabilityTarget_Response{
		Ok:         ok,
		CheckedUrl: checkedURL,
		Message:    msg,
	}, nil
}

func pingHealthURL(u *url.URL, kind string) string {
	base := strings.TrimRight(u.String(), "/")

	switch kind {
	case domain.ObservabilityEngineGrafana:
		return base + "/api/health"
	case domain.ObservabilityEngineLoki, domain.ObservabilityEngineTempo:
		return base + "/ready"
	case domain.ObservabilityEngineVictoriaMetrics:
		return base + "/health"
	default:
		return base
	}
}
