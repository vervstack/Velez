//go:build docker_it

package jobs_test

import (
	"context"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/go-connections/nat"
	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/tests/test_helper"
)

const (
	pgItImage       = "postgres:18"
	pgExporterImage = "prometheuscommunity/postgres-exporter:v0.16.0"
	pgExporterPort  = "9187/tcp"
	pgItPass        = "obs-it-pg-password"
)

var pgMetricNameRe = regexp.MustCompile(`\bpg_[a-z0-9_]+\b`)

func TestObservabilityPostgresExporterMetricNames_RealDocker(t *testing.T) {
	ctx := t.Context()
	cli := test_helper.NewRealDockerAPI(t)

	runID := redisRandHex(t, 5)
	netName := "obs-pg-it-net-" + runID
	pgName := "obs-pg-it-" + runID
	expName := "obs-pge-it-" + runID

	labelsMap := map[string]string{obsFixtureRunLabel: runID}

	netResp, err := cli.NetworkCreate(ctx, netName, network.CreateOptions{Labels: labelsMap})
	require.NoError(t, err)

	t.Cleanup(func() {
		_ = cli.NetworkRemove(context.Background(), netResp.ID)
	})

	pgCfg := &container.Config{
		Image: pgItImage,
		Env: []string{
			"POSTGRES_PASSWORD=" + pgItPass,
			"POSTGRES_DB=obsdb",
		},
		Labels: labelsMap,
	}

	pgCreated, err := cli.ContainerCreate(ctx, pgCfg, nil, &network.NetworkingConfig{
		EndpointsConfig: map[string]*network.EndpointSettings{
			netName: {NetworkID: netResp.ID},
		},
	}, nil, pgName)
	require.NoError(t, err)

	t.Cleanup(func() {
		_ = cli.ContainerRemove(context.Background(), pgCreated.ID, container.RemoveOptions{Force: true})
	})

	require.NoError(t, cli.ContainerStart(ctx, pgCreated.ID, container.StartOptions{}))

	require.Eventually(t, func() bool {
		_, code := execInObsContainer(t, ctx, cli, pgCreated.ID, []string{
			"pg_isready", "-U", "postgres", "-d", "obsdb",
		})

		return code == 0
	}, 90*time.Second, time.Second, "postgres:18 must become ready")

	pgeCfg := &container.Config{
		Image: pgExporterImage,
		Env: []string{
			"DATA_SOURCE_NAME=postgresql://postgres:" + pgItPass + "@" + pgName + ":5432/obsdb?sslmode=disable",
		},
		Labels: labelsMap,
	}
	pgeHost := &container.HostConfig{
		PortBindings: nat.PortMap{
			nat.Port(pgExporterPort): []nat.PortBinding{{HostIP: obsLoopback, HostPort: ""}},
		},
	}

	pgeCreated, err := cli.ContainerCreate(ctx, pgeCfg, pgeHost, &network.NetworkingConfig{
		EndpointsConfig: map[string]*network.EndpointSettings{
			netName: {NetworkID: netResp.ID},
		},
	}, nil, expName)
	require.NoError(t, err)

	t.Cleanup(func() {
		_ = cli.ContainerRemove(context.Background(), pgeCreated.ID, container.RemoveOptions{Force: true})
	})

	require.NoError(t, cli.ContainerStart(ctx, pgeCreated.ID, container.StartOptions{}))

	pgeInfo, err := cli.ContainerInspect(ctx, pgeCreated.ID)
	require.NoError(t, err)

	bindings := pgeInfo.NetworkSettings.Ports[nat.Port(pgExporterPort)]
	require.NotEmpty(t, bindings)
	require.NotEmpty(t, bindings[0].HostPort, "exporter host port must be dynamically allocated, never fixed")

	exporterBase := "http://" + obsLoopback + ":" + bindings[0].HostPort

	var metricsText string

	require.Eventually(t, func() bool {
		code, body, reqErr := obsHTTPGetAuth(ctx, exporterBase, "/metrics", "", "")
		if reqErr != nil || code != 200 {
			return false
		}

		metricsText = string(body)

		return strings.Contains(metricsText, "pg_stat_database_numbackends")
	}, 60*time.Second, time.Second, "postgres_exporter /metrics must serve pg_stat_database metrics")

	for _, metric := range []string{
		"pg_stat_database_numbackends",
		"pg_stat_database_xact_commit",
		"pg_stat_database_xact_rollback",
		"pg_stat_database_blks_hit",
		"pg_stat_database_blks_read",
		"pg_stat_database_deadlocks",
		"pg_database_size_bytes",
		"pg_locks_count",
	} {
		require.Contains(t, metricsText, "# TYPE "+metric+" ", "expected metric %s from real exporter", metric)
	}

	rawDash, err := os.ReadFile("observability_aas_dashboards/velez-postgres.json")
	require.NoError(t, err)

	dash := struct {
		Panels []struct {
			Targets []struct {
				Expr string `json:"expr"`
			} `json:"targets"`
		} `json:"panels"`
	}{}
	require.NoError(t, json.Unmarshal(rawDash, &dash))

	checked := make(map[string]bool)

	for _, panel := range dash.Panels {
		for _, target := range panel.Targets {
			for _, metricName := range pgMetricNameRe.FindAllString(target.Expr, -1) {
				if checked[metricName] {
					continue
				}

				checked[metricName] = true
				require.True(t, strings.Contains(metricsText, "# TYPE "+metricName+" ") ||
					strings.Contains(metricsText, metricName+"{") ||
					strings.Contains(metricsText, metricName+" "),
					"dashboard metric %s must exist in real postgres_exporter output", metricName)
			}
		}
	}

	require.NotEmpty(t, checked)
}
