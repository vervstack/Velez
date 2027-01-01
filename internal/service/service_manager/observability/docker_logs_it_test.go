//go:build docker_it

package observability

import (
	"slices"
	"testing"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
	"github.com/docker/go-connections/nat"
	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
)

func Test_IT_Alloy_LokiLogsPolicyReloadAndRestart(t *testing.T) {
	// No t.Parallel(): tests manage the single label-marked Velez Alloy on this daemon.
	suffix := itHexSuffix(t)
	e := newItEnv(t, "")
	e.guardPreexistingManagedContainers(t)

	ctx := t.Context()

	netName := "velez_it_logs_net_" + suffix
	e.createNetwork(t, netName)

	lokiSvcName := "loki_it_" + suffix
	lokiPort := nat.Port("3100/tcp")
	lokiCfg := &container.Config{
		Image:        "grafana/loki:3.4.2",
		ExposedPorts: nat.PortSet{lokiPort: {}},
		Labels: map[string]string{
			labels.VervServiceLabel:  lokiSvcName,
			labels.LokiInstanceLabel: lokiSvcName,
		},
	}
	lokiHostCfg := &container.HostConfig{
		PortBindings: nat.PortMap{lokiPort: {{HostIP: localhostIP}}},
	}

	lokiID := e.runContainer(t, "velez_it_loki_"+suffix, lokiCfg, lokiHostCfg, netName)
	lokiInfo, err := e.api.ContainerInspect(ctx, lokiID)
	require.NoError(t, err)

	lokiPubPort := publishedHostPort(lokiInfo, domain.LokiDefaultPort)
	require.NotEmpty(t, lokiPubPort)

	lokiBaseURL := "http://127.0.0.1:" + lokiPubPort
	waitHTTP200(t, lokiBaseURL+"/ready", 45*time.Second)

	svcA := "it_svc_a_" + suffix
	svcB := "it_svc_b_" + suffix
	tokenA := "ALOG_" + suffix
	tokenB := "BLOG_" + suffix
	tokenC := "CLOG_" + suffix

	w1ID := e.runLogWorkload(t, netName, "velez_it_w1_"+suffix, svcA, tokenA)
	w2ID := e.runLogWorkload(t, netName, "velez_it_w2_"+suffix, svcB, tokenB)
	w3Name := "velez_it_w3_" + suffix
	w3ID := e.runLogWorkload(t, netName, w3Name, "", tokenC)
	foreignID := e.runLogWorkload(t, netName, alloyContainerBaseName+"_foreign_"+suffix, "it_foreign", "FOREIGN")

	p := e.newPlugin("")

	scrapeDefault := true
	cfg := domain.ObservabilityConfig{
		LogsLink: domain.ObservabilityToolLink{Source: domain.ToolLinkSourceInstance, ServiceName: lokiSvcName},
		LogScrape: domain.LogScrapePolicy{
			ScrapeByDefault: &scrapeDefault,
			Deny:            []string{svcB, w3Name},
		},
	}

	_, err = p.UpdateConfig(ctx, configUpdateReq(cfg))
	require.NoError(t, err)
	require.NoError(t, p.ApplyAlloy(ctx, true))

	alloyInfo := e.findAlloyInspect(t)
	alloyID := alloyInfo.ID

	// Phase 1: svcA lines arrive in Loki under label service=svcA; denied svcB and w3 do not.
	require.Eventually(t, func() bool {
		stats := queryLokiService(t, lokiBaseURL, svcA, time.Time{}, time.Time{})
		if !stats.ok || stats.count == 0 {
			return false
		}

		for _, st := range stats.streams {
			if st["service"] != svcA {
				return false
			}
		}

		return true
	}, 60*time.Second, time.Second, "expected svcA logs with service label in Loki")

	time.Sleep(4 * time.Second)
	require.Zero(t, queryLokiService(t, lokiBaseURL, svcB, time.Time{}, time.Time{}).count)
	require.Zero(t, queryLokiService(t, lokiBaseURL, w3Name, time.Time{}, time.Time{}).count)

	// Phase 2: switch to allowlist [svcB, containerName of w3], default ignore new containers.
	scrapeDefaultFalse := false
	loadedCfg, err := p.GetConfig(ctx)
	require.NoError(t, err)

	loadedDomain := configFromProto(loadedCfg)

	loadedDomain.LogScrape = domain.LogScrapePolicy{
		ScrapeByDefault: &scrapeDefaultFalse,
		Allow:           []string{svcB, w3Name},
	}

	_, err = p.UpdateConfig(ctx, configUpdateReq(loadedDomain))
	require.NoError(t, err)

	beforeApplyIDs := e.serviceContainerIDs(t, svcA, svcB)
	require.NoError(t, p.ApplyAlloy(ctx, true))

	alloyAfter := e.findAlloyInspect(t)
	require.Equal(t, alloyID, alloyAfter.ID, "Alloy must hot-reload without recreate")
	require.Equal(t, w1ID, mustRunningContainerID(t, e.api, w1ID))
	require.Equal(t, w2ID, mustRunningContainerID(t, e.api, w2ID))
	require.Equal(t, w3ID, mustRunningContainerID(t, e.api, w3ID))
	require.Equal(t, foreignID, mustRunningContainerID(t, e.api, foreignID))
	require.Equal(t, beforeApplyIDs, e.serviceContainerIDs(t, svcA, svcB))

	// Allow 6s for any in-flight lines from old policy to land; then evaluate a clean window.
	quietStart := time.Now().Add(6 * time.Second)
	quietEnd := quietStart.Add(8 * time.Second)
	time.Sleep(time.Until(quietEnd.Add(3 * time.Second)))

	nASilent := queryLokiService(t, lokiBaseURL, svcA, quietStart, quietEnd).count
	require.Zero(t, nASilent, "svcA removed from allowlist must stop producing Loki entries")

	require.Eventually(t, func() bool {
		nB := queryLokiService(t, lokiBaseURL, svcB, quietStart, quietEnd).count
		nC := queryLokiService(t, lokiBaseURL, w3Name, quietStart, quietEnd).count

		return nB > 0 && nC > 0
	}, 30*time.Second, time.Second, "allowlisted svcB and container-name w3 must be scraped with service labels")

	// Alloy restart retains rendered config and stays healthy.
	cfgBeforeRestart, err := copyFromContainerFile(ctx, e.api, alloyID, alloyConfigFilePath)
	require.NoError(t, err)
	require.NotEmpty(t, cfgBeforeRestart)

	require.NoError(t, e.api.ContainerRestart(ctx, alloyID, container.StopOptions{}))

	alloyAfterRestart := e.findAlloyInspect(t)
	require.Equal(t, alloyID, alloyAfterRestart.ID)

	alloyHTTPPort := e.alloyPublishedPort(t, alloyAfterRestart, domain.AlloyHttpPort)
	waitHTTP200(t, "http://"+localhostIP+":"+alloyHTTPPort+"/-/healthy", 30*time.Second)

	persistedCfg, err := copyFromContainerFile(ctx, e.api, alloyID, alloyConfigFilePath)
	require.NoError(t, err)
	require.Equal(t, string(cfgBeforeRestart), string(persistedCfg))

	// Simulate Velez restart: fresh local_state Manager loading same file, fresh Plugin.
	dockerWrapper := e.docker
	e2 := newItEnvAtPath(t, dockerWrapper, e.statePath, "")
	p2 := e2.newPlugin("")
	reloadedCfg, err := p2.GetConfig(ctx)
	require.NoError(t, err)
	require.Equal(t, []string{svcB, w3Name}, reloadedCfg.GetLogScrape().GetAllow())
	require.NoError(t, p2.ApplyAlloy(ctx, false))
	require.Equal(t, alloyID, e2.findAlloyInspect(t).ID)
}

func (e *itEnv) runLogWorkload(t *testing.T, netName, name, serviceLabel, token string) string {
	t.Helper()

	cfgSpec := &container.Config{
		Image: "alpine:3.21",
		Cmd:   []string{"sh", "-c", "while true; do echo " + token + "_line; sleep 0.4; done"},
	}
	if serviceLabel != "" {
		cfgSpec.Labels = map[string]string{labels.VervServiceLabel: serviceLabel}
	}

	return e.runContainer(t, name, cfgSpec, nil, netName)
}

func mustRunningContainerID(t *testing.T, api client.APIClient, id string) string {
	t.Helper()

	info, err := api.ContainerInspect(t.Context(), id)
	require.NoError(t, err)
	require.True(t, info.State != nil && info.State.Running)

	return info.ID
}

func (e *itEnv) serviceContainerIDs(t *testing.T, names ...string) []string {
	t.Helper()

	var ids []string

	for _, n := range names {
		list, err := findServiceContainers(t.Context(), e.api, n, "", false)
		require.NoError(t, err)

		for _, item := range list {
			ids = append(ids, item.ID)
		}
	}

	slices.Sort(ids)

	return ids
}
