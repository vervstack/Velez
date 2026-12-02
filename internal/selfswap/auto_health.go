package selfswap

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
	"github.com/docker/go-connections/nat"
	"go.redsock.ru/rerrors"
	"google.golang.org/grpc/codes"
)

const (
	loopbackHost = "127.0.0.1"
	probePeriod  = time.Second
	probeMaxBody = 1024
)

func localHealthUrl(apiPort string) string {
	return "http://" + net.JoinHostPort(loopbackHost, apiPort) + "/api/version"
}

func waitAutoHealth(
	ctx context.Context, cli client.APIClient, replacementId string, healthUrl *url.URL, timeout time.Duration,
) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	transport := &http.Transport{}
	defer transport.CloseIdleConnections()

	probe := &http.Client{
		Timeout:       httpClientTimeout,
		Transport:     transport,
		CheckRedirect: keepProbeEndpoint,
	}

	ticker := time.NewTicker(probePeriod)
	defer ticker.Stop()

	for {
		current, err := cli.ContainerInspect(ctx, replacementId)
		if err == nil && current.State != nil && current.State.Running {
			for _, endpoint := range autoHealthEndpoints(current, healthUrl) {
				if isVelezReady(ctx, probe, endpoint) {
					return nil
				}
			}
		}

		select {
		case <-ctx.Done():
			return rerrors.Wrap(ctx.Err(), "error waiting for Velez API readiness")
		case <-ticker.C:
		}
	}
}

func keepProbeEndpoint(_ *http.Request, _ []*http.Request) error {
	return rerrors.Wrap(http.ErrUseLastResponse)
}

func autoHealthEndpoints(current container.InspectResponse, healthUrl *url.URL) []string {
	if current.HostConfig.NetworkMode.IsHost() {
		return []string{healthUrl.String()}
	}

	if current.NetworkSettings == nil {
		return nil
	}

	var endpoints []string

	for _, network := range current.NetworkSettings.Networks {
		if network != nil && network.IPAddress != "" {
			endpoints = append(endpoints, withHealthAddress(healthUrl, network.IPAddress, healthUrl.Port()))
		}

		if network != nil && network.GlobalIPv6Address != "" {
			endpoints = append(endpoints, withHealthAddress(healthUrl, network.GlobalIPv6Address, healthUrl.Port()))
		}
	}

	apiPort := nat.Port(healthUrl.Port() + "/tcp")
	for _, binding := range current.NetworkSettings.Ports[apiPort] {
		host := binding.HostIP
		switch host {
		case "", "0.0.0.0":
			host = loopbackHost
		case "::":
			host = "::1"
		}

		endpoints = append(endpoints, withHealthAddress(healthUrl, host, binding.HostPort))
	}

	return endpoints
}

func withHealthAddress(healthUrl *url.URL, host, port string) string {
	endpoint := *healthUrl

	endpoint.Host = net.JoinHostPort(host, port)

	return endpoint.String()
}

func isVelezReady(ctx context.Context, probe *http.Client, endpoint string) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return false
	}

	resp, err := probe.Do(req)
	if err != nil {
		return false
	}

	defer func() {
		_ = resp.Body.Close()
	}()

	return isVelezVersionResponse(resp.StatusCode, resp.Body)
}

func isVelezVersionResponse(status int, body io.Reader) bool {
	var response struct {
		Version string     `json:"version"`
		Code    codes.Code `json:"code"`
		Message string     `json:"message"`
	}

	decoder := json.NewDecoder(io.LimitReader(body, probeMaxBody))

	err := decoder.Decode(&response)
	if err != nil {
		return false
	}

	// Protected nodes report the gRPC interceptor's denial on /api/version.
	// This proves the gateway reached the API without giving the supervisor a private key.
	switch status {
	case http.StatusOK:
		return response.Version != ""
	case http.StatusForbidden:
		return response.Code == codes.PermissionDenied && response.Message == "no auth header"
	default:
		return false
	}
}
