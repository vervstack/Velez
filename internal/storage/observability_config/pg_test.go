package observability_config

import (
	"context"
	"database/sql"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
	"github.com/docker/go-connections/nat"
	_ "github.com/lib/pq"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/tests/test_helper"
)

const (
	pgTestNoisy = "noisy"
)

func Test_PgObservabilityStorage_CRUD(t *testing.T) {
	t.Parallel()

	db := newObservabilityTestPostgres(t)
	store := NewPg(db)
	ctx := t.Context()

	empty, err := store.GetConfig(ctx)
	require.NoError(t, err)

	expectedTypes := domain.DefaultObservabilityConfig().MetricsTemplates.TypeOverrides
	require.Equal(t, expectedTypes, empty.MetricsTemplates.TypeOverrides)
	require.True(t, empty.LogScrape.IsScrapeByDefault())
	require.Equal(t,
		domain.DefaultObservabilityConfig().MetricsTemplates.DefaultURL, empty.MetricsTemplates.DefaultURL)

	cfg := domain.ObservabilityConfig{
		GrafanaLink: domain.ObservabilityToolLink{
			Source: domain.ToolLinkSourceInstance, ServiceName: "grafana_main",
		},
		MetricsLink: domain.ObservabilityToolLink{
			Source: domain.ToolLinkSourceExternal, ExternalURL: "http://vm.example.com:8428",
		},
		LogsTemplates: domain.ObservabilityUrlTemplates{
			DefaultURL:    "/explore?left={{service}}",
			TypeOverrides: map[string]string{"service-pgaas": "/loki?{{service}}"},
		},
		LogScrape: domain.LogScrapePolicy{
			ScrapeByDefault: ptrBool(false),
			Deny:            []string{pgTestNoisy, "other"},
			Allow:           []string{pgTestNoisy, "yes"},
		},
	}

	saved, err := store.SaveConfig(ctx, cfg)
	require.NoError(t, err)
	require.Equal(t, []string{pgTestNoisy, "yes"}, saved.LogScrape.Allow)
	require.False(t, saved.LogScrape.IsScrapeByDefault())

	loaded, err := store.GetConfig(ctx)
	require.NoError(t, err)
	require.Equal(t, saved, loaded)
	require.Equal(t,
		domain.DefaultObservabilityConfig().MetricsTemplates.DefaultURL, loaded.MetricsTemplates.DefaultURL)

	missingOv, err := store.GetServiceOverride(ctx, "missing")
	require.NoError(t, err)
	require.Equal(t, domain.ServiceObservabilityOverride{}, missingOv)

	ov1 := domain.ServiceObservabilityOverride{
		HasGrafanaOverride: true,
		GrafanaLink: domain.ObservabilityToolLink{
			Source: domain.ToolLinkSourceExternal, ExternalURL: "https://g1.example.com",
		},
		MetricsPortEnabled: ptrBool(true),
		MetricsPort:        9100,
		MetricsPath:        "/metrics",
	}
	ov2 := domain.ServiceObservabilityOverride{
		MetricsPortEnabled: ptrBool(false),
	}

	_, err = store.UpsertServiceOverride(ctx, "svc_b", ov2)
	require.NoError(t, err)

	_, err = store.UpsertServiceOverride(ctx, "svc_a", ov1)
	require.NoError(t, err)

	gotOv, err := store.GetServiceOverride(ctx, "svc_a")
	require.NoError(t, err)
	require.Equal(t, ov1, gotOv)

	list, err := store.ListServiceOverrides(ctx)
	require.NoError(t, err)
	require.Len(t, list, 2)
	require.Equal(t, ov1, list["svc_a"])
	require.Equal(t, ov2, list["svc_b"])

	_, err = store.UpsertServiceOverride(ctx, "svc_a", ov2)
	require.NoError(t, err)

	gotUpdated, err := store.GetServiceOverride(ctx, "svc_a")
	require.NoError(t, err)
	require.Equal(t, ov2, gotUpdated)

	require.NoError(t, store.DeleteServiceOverride(ctx, "svc_a"))
	require.NoError(t, store.DeleteServiceOverride(ctx, "svc_a"))

	afterDelete, err := store.GetServiceOverride(ctx, "svc_a")
	require.NoError(t, err)
	require.Equal(t, domain.ServiceObservabilityOverride{}, afterDelete)
}

func ptrBool(v bool) *bool {
	return &v
}

func newObservabilityTestPostgres(t *testing.T) *sql.DB {
	t.Helper()

	dockerClient, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, dockerClient.Close()) })

	const (
		pgPort     = nat.Port("5432/tcp")
		pgPassword = "observability-store-test"
	)

	configSpec := &container.Config{
		Image:        "postgres:18",
		Env:          []string{"POSTGRES_PASSWORD=" + pgPassword},
		ExposedPorts: nat.PortSet{pgPort: {}},
	}
	hostConfig := &container.HostConfig{
		PortBindings: nat.PortMap{pgPort: {{HostIP: "127.0.0.1"}}},
	}

	test_helper.EnsurePulled(t, dockerClient, "postgres:18")

	created, err := dockerClient.ContainerCreate(t.Context(), configSpec, hostConfig, nil, nil, "")
	require.NoError(t, err)
	t.Cleanup(func() {
		options := container.RemoveOptions{Force: true, RemoveVolumes: true}
		require.NoError(t, dockerClient.ContainerRemove(context.Background(), created.ID, options))
	})

	require.NoError(t, dockerClient.ContainerStart(t.Context(), created.ID, container.StartOptions{}))

	inspect, err := dockerClient.ContainerInspect(t.Context(), created.ID)
	require.NoError(t, err)

	ports := inspect.NetworkSettings.Ports[pgPort]
	require.Len(t, ports, 1)

	dsn := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword("postgres", pgPassword),
		Host:     net.JoinHostPort("127.0.0.1", ports[0].HostPort),
		Path:     "/postgres",
		RawQuery: "sslmode=disable&connect_timeout=2",
	}

	db, err := sql.Open("postgres", dsn.String())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	require.Eventually(t, func() bool {
		return db.PingContext(t.Context()) == nil
	}, 30*time.Second, 250*time.Millisecond)

	migrations := os.DirFS(filepath.Join("..", "..", "..", "migrations"))
	migrator, err := goose.NewProvider(goose.DialectPostgres, db, migrations)
	require.NoError(t, err)

	_, err = migrator.Up(t.Context())
	require.NoError(t, err)

	return db
}
