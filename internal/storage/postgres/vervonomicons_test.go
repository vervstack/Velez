package postgres

import (
	"context"
	"database/sql"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
	"github.com/docker/go-connections/nat"
	_ "github.com/lib/pq"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/storage/postgres/generated/services_queries"
	"go.vervstack.ru/Velez/tests/test_helper"
)

func TestVervonomiconCompareAndSetPostgres(t *testing.T) {
	t.Parallel()

	db := newVervonomiconTestPostgres(t)
	store := New(db, "").Vervonomicons()
	ctx := t.Context()
	original := map[string][]byte{"index": []byte("original")}
	updated := map[string][]byte{"index": []byte("updated")}
	changed, err := store.CompareAndSet(ctx, "service", nil, original)
	require.NoError(t, err)
	require.True(t, changed)

	changed, err = store.CompareAndSet(ctx, "service", nil, updated)
	require.NoError(t, err)
	require.False(t, changed)

	var (
		successes atomic.Int32
		group     sync.WaitGroup
	)

	for range 2 {
		group.Add(1)

		go func() {
			defer group.Done()

			success, compareErr := store.CompareAndSet(ctx, "service", original, updated)
			if compareErr != nil {
				t.Errorf("compare and set: %v", compareErr)
			}

			if success {
				successes.Add(1)
			}
		}()
	}

	group.Wait()
	require.EqualValues(t, 1, successes.Load())

	got, err := store.Get(ctx, "service")
	require.NoError(t, err)
	require.Equal(t, updated, got)

	changed, err = store.CompareAndSet(ctx, "service", original, nil)
	require.NoError(t, err)
	require.False(t, changed)

	changed, err = store.CompareAndSet(ctx, "service", nil, nil)
	require.NoError(t, err)
	require.False(t, changed)

	changed, err = store.CompareAndSet(ctx, "service", updated, nil)
	require.NoError(t, err)
	require.True(t, changed)

	changed, err = store.CompareAndSet(ctx, "service", nil, nil)
	require.NoError(t, err)
	require.True(t, changed)

	changed, err = store.CompareAndSet(ctx, "service", nil, original)
	require.NoError(t, err)
	require.True(t, changed)
}

func Test_VervonomiconStorage_Postgres(t *testing.T) {
	t.Parallel()

	db := newVervonomiconTestPostgres(t)
	storage := New(db, "")
	store := storage.Vervonomicons()
	ctx := t.Context()

	files, err := store.Get(ctx, "service")
	require.NoError(t, err)
	require.Nil(t, files)

	original := map[string][]byte{
		"vervonomicon.yaml": []byte("version: '1'\n"),
		"deploy/app.yaml":   {0, 1, 2, 255},
	}

	err = store.Put(ctx, "service", original)
	require.NoError(t, err)

	files, err = store.Get(ctx, "service")
	require.NoError(t, err)
	require.Equal(t, original, files)

	updated := map[string][]byte{"deployment.yaml": []byte("app: {}\n")}

	err = store.Put(ctx, "service", updated)
	require.NoError(t, err)

	files, err = store.Get(ctx, "service")
	require.NoError(t, err)
	require.Equal(t, updated, files)

	files, err = store.Get(ctx, "other")
	require.NoError(t, err)
	require.Nil(t, files)

	err = storage.Services().UpsertService(ctx, "service", "service")
	require.NoError(t, err)

	err = storage.Services().Delete(ctx, "service")
	require.NoError(t, err)

	files, err = store.Get(ctx, "service")
	require.NoError(t, err)
	require.Nil(t, files)

	err = storage.Services().UpsertService(ctx, "adopted", "adopted")
	require.NoError(t, err)

	err = store.Put(ctx, "adopted", original)
	require.NoError(t, err)

	queries := services_queries.New(db)
	row, err := queries.GetByName(ctx, "adopted")
	require.NoError(t, err)

	params := services_queries.DeleteAdoptedServiceParams{ID: row.ID + 1, Name: "adopted"}
	count, err := queries.DeleteAdoptedService(ctx, params)
	require.NoError(t, err)
	require.Zero(t, count)

	files, err = store.Get(ctx, "adopted")
	require.NoError(t, err)
	require.Equal(t, original, files)

	params.ID = row.ID
	count, err = queries.DeleteAdoptedService(ctx, params)
	require.NoError(t, err)
	require.EqualValues(t, 1, count)

	files, err = store.Get(ctx, "adopted")
	require.NoError(t, err)
	require.Nil(t, files)
}

func newVervonomiconTestPostgres(t *testing.T) *sql.DB {
	t.Helper()

	dockerClient, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, dockerClient.Close()) })

	const pgPort nat.Port = "5432/tcp"

	config := &container.Config{
		Image:        "postgres:18",
		Env:          []string{"POSTGRES_PASSWORD=vervonomicon-test"},
		ExposedPorts: nat.PortSet{pgPort: struct{}{}},
	}
	hostConfig := &container.HostConfig{
		PortBindings: nat.PortMap{pgPort: {{HostIP: "127.0.0.1"}}},
	}

	test_helper.EnsurePulled(t, dockerClient, "postgres:18")

	created, err := dockerClient.ContainerCreate(t.Context(), config, hostConfig, nil, nil, "")
	require.NoError(t, err)
	t.Cleanup(func() {
		options := container.RemoveOptions{Force: true, RemoveVolumes: true}
		removeErr := dockerClient.ContainerRemove(context.Background(), created.ID, options)
		require.NoError(t, removeErr)
	})

	startOptions := container.StartOptions{}

	err = dockerClient.ContainerStart(t.Context(), created.ID, startOptions)
	require.NoError(t, err)

	inspect, err := dockerClient.ContainerInspect(t.Context(), created.ID)
	require.NoError(t, err)

	ports := inspect.NetworkSettings.Ports[pgPort]
	require.Len(t, ports, 1)

	dsn := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword("postgres", "vervonomicon-test"),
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

func Test_ServiceDependenciesStorage_Reconcile(t *testing.T) {
	t.Parallel()

	db := newVervonomiconTestPostgres(t)
	store := New(db, "").ServiceDependencies()
	ctx := t.Context()
	err := store.UpsertDependency(ctx, "app", "old", "http")
	require.NoError(t, err)

	err = store.UpsertDependency(ctx, "app", "kept", "tcp")
	require.NoError(t, err)

	err = store.UpsertDependency(ctx, "app", "new", "")
	require.NoError(t, err)

	err = store.DeleteDependency(ctx, "app", "old")
	require.NoError(t, err)

	dependencies, err := store.GetDependencies(ctx, "app")
	require.NoError(t, err)
	require.Len(t, dependencies, 2)

	protocols := make(map[string]string, len(dependencies))
	for _, dependency := range dependencies {
		protocols[dependency.TargetService] = dependency.Proto
	}

	require.Equal(t, map[string]string{"kept": "tcp", "new": ""}, protocols)
}
