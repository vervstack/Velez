//go:build docker_it

package observability

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/docker/client"
	"github.com/stretchr/testify/require"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/clients/node_clients/docker"
	"go.vervstack.ru/Velez/internal/clients/node_clients/docker/dockerutils"
	"go.vervstack.ru/Velez/internal/clients/node_clients/local_state"
	"go.vervstack.ru/Velez/internal/config"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/storage"
	"go.vervstack.ru/Velez/internal/storage/observability_config"
)

type itEnv struct {
	docker    *docker.Docker
	api       client.APIClient
	store     storage.ObservabilityStorage
	statePath string
	scrapeInt string
}

func newItEnv(t *testing.T, scrapeInterval string) *itEnv {
	t.Helper()

	dockerWrapper, err := docker.NewClient(nil)
	require.NoError(t, err)

	return newItEnvAtPath(t, dockerWrapper, filepathDirForState(t), scrapeInterval)
}

func filepathDirForState(t *testing.T) string {
	t.Helper()

	return t.TempDir() + "/local_state.json"
}

func newItEnvAtPath(
	t *testing.T, dockerWrapper *docker.Docker, statePath string, scrapeInterval string,
) *itEnv {
	t.Helper()

	var cfg config.Config

	cfg.Environment.LocalStatePath = statePath

	manager := local_state.NewSecurityManager(cfg)
	require.NoError(t, manager.Start())

	return &itEnv{
		docker:    dockerWrapper,
		api:       dockerWrapper.Client(),
		store:     observability_config.NewLocal(manager),
		statePath: statePath,
		scrapeInt: scrapeInterval,
	}
}

func (e *itEnv) newPlugin(scrapeInterval string) *Plugin {
	interval := e.scrapeInt
	if scrapeInterval != "" {
		interval = scrapeInterval
	}

	rt := container_runtime.NewResolver(e.api, e.docker.Host(), nil, nil)

	return NewPlugin(Deps{
		ObsStorage:      e.store,
		Docker:          e.docker,
		RuntimeResolver: rt,
		ScrapeInterval:  interval,
		IsCluster:       func() bool { return false },
	})
}

func (e *itEnv) guardPreexistingManagedContainers(t *testing.T) {
	t.Helper()

	ctx := t.Context()
	preexisting := map[string]struct{}{}

	for _, lbl := range []string{labels.AlloyCollectorLabel, CadvisorLabel, labels.PostgresExporterLabel} {
		list, err := listContainersByLabel(ctx, e.api, lbl, "", false)
		require.NoError(t, err)

		for _, item := range list {
			preexisting[item.ID] = struct{}{}
		}
	}

	_, volErr := e.api.VolumeInspect(ctx, alloyVolumeName)
	hadVolume := volErr == nil

	t.Cleanup(func() {
		cleanCtx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()

		for _, lbl := range []string{labels.AlloyCollectorLabel, CadvisorLabel, labels.PostgresExporterLabel} {
			list, err := listContainersByLabel(cleanCtx, e.api, lbl, "", false)
			if err != nil {
				continue
			}

			for _, item := range list {
				if _, existed := preexisting[item.ID]; existed {
					continue
				}

				_ = e.api.ContainerRemove(cleanCtx, item.ID, container.RemoveOptions{Force: true, RemoveVolumes: true})
			}
		}

		if !hadVolume {
			_ = e.api.VolumeRemove(cleanCtx, alloyVolumeName, true)
		}
	})
}

func (e *itEnv) createNetwork(t *testing.T, name string) string {
	t.Helper()

	id, err := dockerutils.CreateNetworkWithOptions(t.Context(), e.api, name, dockerutils.CreateNetworkOptions{})
	require.NoError(t, err)

	t.Cleanup(func() {
		cleanCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()

		res, inspectErr := e.api.NetworkInspect(cleanCtx, id, network.InspectOptions{})
		if inspectErr == nil {
			for cid := range res.Containers {
				_ = e.api.NetworkDisconnect(cleanCtx, id, cid, true)
			}
		}

		_ = e.api.NetworkRemove(cleanCtx, id)
	})

	return id
}

func (e *itEnv) runContainer(
	t *testing.T, name string, cfgSpec *container.Config, hostCfg *container.HostConfig, networkName string,
) string {
	t.Helper()

	_, err := dockerutils.PullImage(t.Context(), e.api, cfgSpec.Image, false)
	require.NoError(t, err)

	netCfg := &network.NetworkingConfig{}
	if networkName != "" {
		netCfg.EndpointsConfig = map[string]*network.EndpointSettings{networkName: {}}
	}

	created, err := e.api.ContainerCreate(t.Context(), cfgSpec, hostCfg, netCfg, nil, name)
	require.NoError(t, err)
	t.Cleanup(func() {
		cleanCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()

		_ = e.api.ContainerRemove(cleanCtx, created.ID, container.RemoveOptions{Force: true, RemoveVolumes: true})
	})

	require.NoError(t, e.api.ContainerStart(t.Context(), created.ID, container.StartOptions{}))

	return created.ID
}

func (e *itEnv) findAlloyInspect(t *testing.T) container.InspectResponse {
	t.Helper()

	list, err := listContainersByLabel(t.Context(), e.api, labels.AlloyCollectorLabel, "", false)
	require.NoError(t, err)

	var chosen string

	for _, item := range list {
		if item.Labels[labels.AlloyCollectorLabel] == "" {
			continue
		}

		chosen = item.ID
		if slices.Contains(item.Names, "/"+alloyContainerBaseName) {
			chosen = item.ID

			break
		}
	}

	require.NotEmpty(t, chosen, "expected Velez Alloy container to exist")

	info, err := inspectContainer(t.Context(), e.api, chosen)
	require.NoError(t, err)

	return info
}

func (e *itEnv) alloyPublishedPort(t *testing.T, info container.InspectResponse, containerPort int) string {
	t.Helper()

	hp := publishedHostPort(info, containerPort)
	require.NotEmpty(t, hp, "Alloy port %d should be published on localhost", containerPort)

	return hp
}

func itHexSuffix(t *testing.T) string {
	t.Helper()

	var b [4]byte

	_, err := rand.Read(b[:])
	require.NoError(t, err)

	return hex.EncodeToString(b[:])
}

func randomBytesHex(t *testing.T, n int) string {
	t.Helper()

	b := make([]byte, n)
	_, err := rand.Read(b)
	require.NoError(t, err)

	return hex.EncodeToString(b)
}

func configUpdateReq(cfg domain.ObservabilityConfig) *velez_api.UpdateObservabilityConfig_Request {
	return &velez_api.UpdateObservabilityConfig_Request{Config: configToProto(cfg)}
}

func httpGetStatus(t *testing.T, rawURL string) (int, string, error) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return 0, "", rerrors.Wrap(err)
	}

	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		return 0, "", rerrors.Wrap(err)
	}

	defer func() { _ = resp.Body.Close() }()

	body, readErr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if readErr != nil {
		return resp.StatusCode, "", rerrors.Wrap(readErr)
	}

	return resp.StatusCode, string(body), nil
}

func waitHTTP200(t *testing.T, rawURL string, timeout time.Duration) {
	t.Helper()

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		code, _, err := httpGetStatus(t, rawURL)
		if err == nil && code == http.StatusOK {
			return
		}

		time.Sleep(500 * time.Millisecond)
	}

	t.Fatalf("URL %s did not return 200 within %s", rawURL, timeout)
}

type lokiQueryResponse struct {
	Status string `json:"status"`
	Data   struct {
		Result []struct {
			Stream map[string]string `json:"stream"`
			Values [][]string        `json:"values"`
		} `json:"result"`
	} `json:"data"`
}

type lokiLineStats struct {
	ok      bool
	count   int
	lines   []string
	streams []map[string]string
}

func queryLokiService(t *testing.T, lokiBaseURL, serviceLabel string, start, end time.Time) lokiLineStats {
	t.Helper()

	q := url.Values{
		"query":     {`{service=` + strconv.Quote(serviceLabel) + `}`},
		"limit":     {"500"},
		"direction": {"backward"},
	}

	if start.IsZero() {
		start = time.Now().Add(-2 * time.Hour)
	}

	if end.IsZero() {
		end = time.Now().Add(2 * time.Minute)
	}

	q.Set("start", strconv.FormatInt(start.UnixNano(), 10))
	q.Set("end", strconv.FormatInt(end.UnixNano(), 10))

	code, body, err := httpGetStatus(t, strings.TrimRight(lokiBaseURL, "/")+"/loki/api/v1/query_range?"+q.Encode())
	if err != nil || code != http.StatusOK {
		return lokiLineStats{}
	}

	var parsed lokiQueryResponse

	if json.Unmarshal([]byte(body), &parsed) != nil {
		return lokiLineStats{}
	}

	stats := lokiLineStats{ok: true}
	for _, stream := range parsed.Data.Result {
		stats.streams = append(stats.streams, stream.Stream)

		stats.count += len(stream.Values)

		for _, pair := range stream.Values {
			if len(pair) >= 2 {
				stats.lines = append(stats.lines, pair[1])
			}
		}
	}

	return stats
}
