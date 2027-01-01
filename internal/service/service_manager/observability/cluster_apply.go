package observability

import (
	"context"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/docker/docker/client"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

const (
	remoteDockerPingTimeoutSec = 3
	remoteDockerTimeoutSec     = 15
	maxClusterNodesLimit       = 1000
)

func (p *Plugin) applyAlloyRemoteNodes(
	ctx context.Context, cfg domain.ObservabilityConfig, overrides domain.ServiceObservabilityOverrides,
) error {
	if p.deps.Storage == nil || p.deps.Storage.Nodes() == nil {
		return nil
	}

	list, err := p.deps.Storage.Nodes().List(ctx, domain.ListNodesReq{
		Paging: domain.Paging{Limit: maxClusterNodesLimit},
	})
	if err != nil {
		return rerrors.Wrap(err, "error listing cluster nodes for Alloy apply")
	}

	ownID, ownErr := p.deps.Storage.Nodes().GetOwnNodeId(ctx)

	var errs []string

	for _, node := range list.Nodes {
		if ownErr == nil && node.Id == int64(ownID) {
			continue
		}

		if !node.IsEnabled || strings.TrimSpace(node.Addr) == "" {
			continue
		}

		err := p.applyAlloyOnRemoteNode(ctx, node.Name, node.Addr, cfg, overrides)
		if err != nil {
			errs = append(errs, err.Error())
		}
	}

	if len(errs) > 0 {
		return rerrors.Wrap(user_errors.ErrObservabilityAlloyApply, strings.Join(errs, "; "))
	}

	return nil
}

func (p *Plugin) applyAlloyOnRemoteNode(
	ctx context.Context, nodeName, nodeAddr string, cfg domain.ObservabilityConfig,
	overrides domain.ServiceObservabilityOverrides,
) error {
	host := nodeHostFromAddr(nodeAddr)
	if host == "" {
		return rerrors.Wrap(user_errors.ErrObservabilityAlloyApply, "node "+nodeName+" has invalid address "+nodeAddr)
	}

	daemonHost := "tcp://" + net.JoinHostPort(host, "2375")

	cli, err := client.NewClientWithOpts(
		client.WithHost(daemonHost),
		client.WithAPIVersionNegotiation(),
		client.WithTimeout(remoteDockerTimeoutSec*time.Second),
	)
	if err != nil {
		return rerrors.Wrap(user_errors.ErrObservabilityAlloyApply, "node "+nodeName+" docker client: "+err.Error())
	}

	defer func() { _ = cli.Close() }()

	pingCtx, cancel := context.WithTimeout(ctx, remoteDockerPingTimeoutSec*time.Second)
	defer cancel()

	_, err = cli.Ping(pingCtx)
	if err != nil {
		return rerrors.Wrap(user_errors.ErrObservabilityAlloyApply, "node "+nodeName+" unreachable: "+err.Error())
	}

	renderIn := AlloyRenderInput{Config: cfg}

	// Remote nodes push to cross-node-reachable endpoints (external URLs or explicit browser URLs).
	if isLinkLinked(cfg.LogsLink) {
		if base := crossNodeBackendBase(cfg.LogsLink); base != "" {
			renderIn.LokiPushURL = base
		}
	}

	if isLinkLinked(cfg.MetricsLink) {
		if base := crossNodeBackendBase(cfg.MetricsLink); base != "" {
			renderIn.VictoriaMetricsURL = base
		}
	}

	if isLinkLinked(cfg.TracesLink) && cfg.TracesLink.Source == domain.ToolLinkSourceExternal {
		target, tErr := tempoOtlpTargetFromURL(cfg.TracesLink.ExternalURL)
		if tErr == nil {
			renderIn.TempoOTLPEndpoint = target
		}
	}

	desired := RenderAlloyConfig(renderIn)

	err = p.applyAlloyToDaemon(ctx, cli, desired, true, []string{bridgeNetworkName})
	if err != nil {
		return rerrors.Wrap(user_errors.ErrObservabilityAlloyApply, "node "+nodeName+": "+err.Error())
	}

	return nil
}

func crossNodeBackendBase(link domain.ObservabilityToolLink) string {
	if link.Source == domain.ToolLinkSourceExternal {
		return strings.TrimRight(link.ExternalURL, "/")
	}

	if link.BrowserURL != "" {
		return strings.TrimRight(link.BrowserURL, "/")
	}

	return ""
}

func nodeHostFromAddr(addr string) string {
	trimmed := strings.TrimSpace(addr)
	if strings.Contains(trimmed, "://") {
		u, err := url.Parse(trimmed)
		if err != nil {
			return ""
		}

		return u.Hostname()
	}

	h, _, err := net.SplitHostPort(trimmed)
	if err == nil {
		return h
	}

	return trimmed
}
