//go:build e2e_full

package e2e

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/containerd/errdefs"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"github.com/docker/docker/client"
	"github.com/docker/go-connections/nat"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/domain/probes"
)

const (
	webServerFixtureImage = "nginx:alpine"
	webServerConfigPath   = "/etc/nginx/nginx.conf"
	webServerSitesPath    = "/etc/nginx/conf.d"
	webServerHttpPort     = 80
	webServerHttpsPort    = 443
)

type WebServerSuite struct {
	suite.Suite
	plane Plane
}

func (s *WebServerSuite) Test_CreateAndDrop() {
	t := s.T()
	t.Parallel()

	name := "e2e-webserver-" + string(s.plane.Mode)
	env := s.plane.NewEnvironment(t, WithContainerSuffix(name))
	containerName := name + "_" + name
	volumeName := name + "_conf"
	client := velez_api.NewWebServerAPIClient(env.grpcConn)
	removeWebServerFixtureOnCleanup(t, env, containerName, volumeName)

	req := newWebServerFixtureRequest(name)
	created, err := client.CreateWebServer(t.Context(), req)
	require.NoError(t, err)
	createTask := env.AwaitTask(t, created.GetEntityId(), created.GetAction())
	require.Equal(t, velez_api.TaskStatus_DONE, createTask.GetStatus(), createTask.GetError())

	requireWebServerDiscovery(t, env, client, req)
	inspect := requireWebServerMounts(t, env, name, containerName, volumeName)
	requireWebServerHTTP(t, env, webServerHttpPort)

	dropReq := &velez_api.DropWebServer_Request{Name: name}
	dropped, err := client.DropWebServer(t.Context(), dropReq)
	require.NoError(t, err)
	dropTask := env.AwaitTask(t, dropped.GetEntityId(), dropped.GetAction())
	require.Equal(t, velez_api.TaskStatus_DONE, dropTask.GetStatus(), dropTask.GetError())

	_, err = env.DockerClient().ContainerInspect(t.Context(), inspect.ID)
	require.True(t, errdefs.IsNotFound(err), "expected container removal, got %v", err)
	requireWebServerVolume(t, env, name, volumeName)
}

//nolint:tparallel // The suite method calls t.Parallel inside RunPlaneSuite.
func Test_WebServer(t *testing.T) {
	t.Parallel()

	RunPlaneSuite(t, Planes, func(plane Plane) suite.TestingSuite {
		return &WebServerSuite{plane: plane}
	})
}

func newWebServerFixtureRequest(name string) *velez_api.CreateWebServer_Request {
	image := webServerFixtureImage

	return &velez_api.CreateWebServer_Request{Name: name, Image: &image}
}

func removeWebServerFixtureOnCleanup(t *testing.T, env *TestEnvironment, name, volumeName string) {
	t.Helper()

	docker := env.DockerClient()
	t.Cleanup(func() {
		ctx := context.Background()
		remove := container.RemoveOptions{Force: true}

		_ = docker.ContainerRemove(ctx, name, remove)
		_ = docker.VolumeRemove(ctx, volumeName, true)
	})
}

func requireWebServerDiscovery(
	t *testing.T, env *TestEnvironment, client velez_api.WebServerAPIClient, req *velez_api.CreateWebServer_Request,
) {
	t.Helper()

	name := req.GetName()
	getReq := &velez_api.GetWebServer_Request{Name: name}
	got, err := client.GetWebServer(t.Context(), getReq)
	require.NoError(t, err)
	instance := got.GetInstance()
	require.Equal(t, name, instance.GetName())
	require.Equal(t, req.GetImage(), instance.GetImage())
	require.EqualValues(t, webServerHttpPort, instance.GetHttpPort())
	require.EqualValues(t, webServerHttpsPort, instance.GetHttpsPort())
	require.Equal(t, "running", instance.GetStatus())

	listReq := &velez_api.ListWebServers_Request{}
	listed, err := client.ListWebServers(t.Context(), listReq)
	require.NoError(t, err)
	require.Len(t, listed.GetInstances(), 1)
	require.Equal(t, name, listed.GetInstances()[0].GetName())

	catalogReq := &velez_api.ListServices_Request{}
	catalog, err := env.ServiceApiClient().ListServices(t.Context(), catalogReq)
	require.NoError(t, err)
	service := findServiceByName(catalog.GetServices(), name)
	require.NotNil(t, service)
	require.Contains(t, service.GetLabels(), "service-webserver")

	detailReq := &velez_api.GetService_Request{Name: name}
	detail, err := env.ServiceApiClient().GetService(t.Context(), detailReq)
	require.NoError(t, err)
	require.Equal(t, name, detail.GetVervService().GetName())
	require.Contains(t, detail.GetVervService().GetLabels(), "service-webserver")
}

func requireWebServerMounts(
	t *testing.T, env *TestEnvironment, name, containerName, volumeName string,
) container.InspectResponse {
	t.Helper()

	docker := env.DockerClient()
	inspected, err := docker.ContainerInspect(t.Context(), containerName)
	require.NoError(t, err)
	require.True(t, inspected.State.Running)
	require.Equal(t, container.RestartPolicyAlways, inspected.HostConfig.RestartPolicy.Name)
	require.Equal(t, name, inspected.Config.Labels[labels.VervServiceLabel])
	require.Equal(t, "true", inspected.Config.Labels[labels.CreatedWithVelezLabel])
	requireWebServerPort(t, inspected.HostConfig.PortBindings, "80/tcp", webServerHttpPort)
	requireWebServerPort(t, inspected.HostConfig.PortBindings, "443/tcp", webServerHttpsPort)
	requireWebServerVolume(t, env, name, volumeName)
	requireVolumeMountAt(t, inspected, webServerSitesPath, volumeName)
	requireVolumeMountAt(t, inspected, webServerConfigPath, volumeName)

	config := execInContainer(t, docker, inspected.ID, "cat", webServerConfigPath)
	require.Contains(t, config, "worker_rlimit_nofile 4096")
	require.Contains(t, config, "worker_connections 1024")
	require.Contains(t, config, "log_format json_combined escape=json")
	require.Contains(t, config, "access_log /var/log/nginx/access.log json_combined")
	require.Contains(t, config, "include /etc/nginx/conf.d/*.conf")

	files := execInContainer(t, docker, inspected.ID, "ls", "-a", webServerSitesPath)
	require.Contains(t, files, "_sample.conf.disabled")
	for _, file := range strings.Fields(files) {
		require.False(t, strings.HasSuffix(file, ".conf") && !strings.HasPrefix(file, "."), file)
	}

	return inspected
}

func requireWebServerPort(t *testing.T, bindings nat.PortMap, internal nat.Port, external int) {
	t.Helper()

	bound := bindings[internal]
	require.NotEmpty(t, bound)
	require.Equal(t, strconv.Itoa(external), bound[0].HostPort)
}

func requireWebServerVolume(t *testing.T, env *TestEnvironment, name, volumeName string) {
	t.Helper()

	volume, err := env.DockerClient().VolumeInspect(t.Context(), volumeName)
	require.NoError(t, err)
	require.Equal(t, name, volume.Labels[labels.VervServiceLabel])
	require.Equal(t, env.Cfg.Environment.ContainerSuffix, volume.Labels[labels.SuffixLabel])
}

func requireWebServerHTTP(t *testing.T, env *TestEnvironment, port uint32) {
	t.Helper()

	client := env.DindHttpClient()
	client.Timeout = 2 * time.Second
	address := "http://" + dindGatewayAddr(t, int(port))
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, address, nil)
	require.NoError(t, err)

	require.Eventually(t, func() bool {
		resp, err := client.Do(req)
		if err != nil {
			return false
		}
		defer func() { _ = resp.Body.Close() }()

		return resp.StatusCode == http.StatusOK && strings.HasPrefix(resp.Header.Get("Server"), "nginx")
	}, 10*time.Second, 200*time.Millisecond)
}

func (s *WebServerSuite) Test_OnboardRestartNow() {
	t := s.T()
	t.Parallel()

	name := "web-now-" + string(s.plane.Mode)
	env := s.plane.NewEnvironment(t, WithContainerSuffix(name))
	docker := env.DockerClient()
	source, sidecar := startExternalWebServer(t, env, name, false)
	client := velez_api.NewWebServerAPIClient(env.grpcConn)

	probe := &velez_api.Probe{
		Type:           velez_api.Probe_HTTP,
		Target:         &velez_api.Probe_HttpTarget_{HttpTarget: &velez_api.Probe_HttpTarget{Path: "/", ExpectedStatus: 200}},
		IntervalSecond: 5, TimeoutSecond: 3, Retries: 12,
	}
	req := &velez_api.OnboardWebServer_Request{ContainerName: name, RestartNow: true, ReadinessProbe: probe}
	registered, err := client.OnboardWebServer(t.Context(), req)
	require.NoError(t, err)
	require.Equal(t, name, registered.GetName())
	requireWebServerTask(t, env, registered.GetEntityId(), registered.GetAction())

	adopted := requireAdoptedWebServer(t, env, client, name, source, sidecar)
	gotProbe, err := probes.Unpack(adopted.Config.Labels, probes.ReadinessLabel)
	require.NoError(t, err)
	require.Equal(t, probe.GetHttpTarget().GetPath(), gotProbe.GetHttpTarget().GetPath())
	require.Equal(t, probe.GetHttpTarget().GetExpectedStatus(), gotProbe.GetHttpTarget().GetExpectedStatus())
	require.Equal(t, probe.GetIntervalSecond(), gotProbe.GetIntervalSecond())

	dropReq := &velez_api.DropWebServer_Request{Name: name}
	dropped, err := client.DropWebServer(t.Context(), dropReq)
	require.NoError(t, err)
	requireWebServerTask(t, env, dropped.GetEntityId(), dropped.GetAction())

	got, err := docker.ContainerInspect(t.Context(), name)
	require.NoError(t, err)
	require.Equal(t, source.ID, got.ID)
	require.True(t, got.State.Running)
	require.NotContains(t, got.Config.Labels, labels.WebServerInstanceLabel)
	_, err = docker.ContainerInspect(t.Context(), adopted.ID)
	require.True(t, errdefs.IsNotFound(err), "expected removal of replacement, got %v", err)
	requireReattachedWebServerSidecar(t, docker, got, sidecar, "web-sidecar-"+name)

	getReq := &velez_api.GetWebServer_Request{Name: name}
	_, err = client.GetWebServer(t.Context(), getReq)
	require.ErrorContains(t, err, "WebServer not found")
	requireWebServerHTTP(t, env, webServerPublishedPort(t, got))
}

func (s *WebServerSuite) Test_OnboardRestartLater() {
	t := s.T()
	t.Parallel()

	containerName := "web-later-" + string(s.plane.Mode)
	name := "adopted-" + containerName
	env := s.plane.NewEnvironment(t, WithContainerSuffix(containerName))
	source, sidecar := startExternalWebServer(t, env, containerName, true)
	client := velez_api.NewWebServerAPIClient(env.grpcConn)

	req := &velez_api.OnboardWebServer_Request{ContainerName: containerName, Name: &name}
	pending, err := client.OnboardWebServer(t.Context(), req)
	require.NoError(t, err)
	require.Equal(t, name, pending.GetName())
	require.Empty(t, pending.GetAction())

	requireExternalWebServerDiscovery(t, client, name, webServerPublishedPort(t, source), true)
	current, err := env.DockerClient().ContainerInspect(t.Context(), containerName)
	require.NoError(t, err)
	require.Equal(t, source.ID, current.ID)
	require.Equal(t, source.State.StartedAt, current.State.StartedAt)
	require.Equal(t, source.Config.Labels, current.Config.Labels)

	currentSidecar, err := env.DockerClient().ContainerInspect(t.Context(), sidecar.ID)
	require.NoError(t, err)
	require.Equal(t, sidecar.State.StartedAt, currentSidecar.State.StartedAt)

	applyReq := &velez_api.ApplyWebServerOnboarding_Request{Name: name}
	applied, err := client.ApplyWebServerOnboarding(t.Context(), applyReq)
	require.NoError(t, err)
	requireWebServerTask(t, env, applied.GetEntityId(), applied.GetAction())
	requireAdoptedWebServer(t, env, client, name, source, sidecar)
}

func startExternalWebServer(t *testing.T, env *TestEnvironment, name string, isIdBased bool) (
	root, sidecar container.InspectResponse,
) {
	t.Helper()

	docker := env.DockerClient()
	ensureImagePresent(t, docker, webServerFixtureImage)

	bindSource := "/tmp/" + name
	cfg := &container.Config{
		Image: webServerFixtureImage, Labels: map[string]string{testCaseNameLabel: t.Name()},
		Entrypoint: []string{"/bin/sh", "-ec"},
		Cmd: []string{`printf 'server { listen 80; location / { return 200 "external config"; } }\n' >/etc/nginx/conf.d/default.conf
exec nginx -g 'daemon off;'`},
	}
	hostCfg := &container.HostConfig{
		Binds:        []string{bindSource + ":" + webServerSitesPath},
		PortBindings: nat.PortMap{"80/tcp": {{HostIP: "0.0.0.0"}}},
	}
	root = createExternalWebServerContainer(t, docker, name, cfg, hostCfg)

	sidecarCfg := &container.Config{
		Image: webServerFixtureImage, Labels: map[string]string{testCaseNameLabel: t.Name()},
		Entrypoint: []string{"/bin/sh", "-ec"}, Cmd: []string{"exec sleep 3600"},
	}
	target := name
	if isIdBased {
		target = root.ID
	}

	sidecarHost := &container.HostConfig{NetworkMode: container.NetworkMode("container:" + target)}
	sidecar = createExternalWebServerContainer(t, docker, "web-sidecar-"+name, sidecarCfg, sidecarHost)

	requireWebServerHTTP(t, env, webServerPublishedPort(t, root))

	return root, sidecar
}

func createExternalWebServerContainer(
	t *testing.T, docker client.APIClient, name string, cfg *container.Config, hostCfg *container.HostConfig,
) container.InspectResponse {
	t.Helper()

	created, err := docker.ContainerCreate(t.Context(), cfg, hostCfg, nil, nil, name)
	require.NoError(t, err)

	t.Cleanup(func() {
		ctx := context.Background()
		opts := container.RemoveOptions{Force: true}
		for _, ref := range []string{name, created.ID, "velez-backup-" + created.ID} {
			_ = docker.ContainerRemove(ctx, ref, opts)
		}
	})

	err = docker.ContainerStart(t.Context(), created.ID, container.StartOptions{})
	require.NoError(t, err)

	info, err := docker.ContainerInspect(t.Context(), created.ID)
	require.NoError(t, err)

	return info
}

func requireAdoptedWebServer(
	t *testing.T, env *TestEnvironment, client velez_api.WebServerAPIClient, name string,
	source, sidecar container.InspectResponse,
) container.InspectResponse {
	t.Helper()

	docker := env.DockerClient()
	current, err := docker.ContainerInspect(t.Context(), strings.TrimPrefix(source.Name, "/"))
	require.NoError(t, err)
	require.NotEqual(t, source.ID, current.ID)
	require.True(t, current.State.Running)
	require.Equal(t, name, current.Config.Labels[labels.VervServiceLabel])
	require.Equal(t, source.ID, current.Config.Labels[labels.WebServerOriginalIdLabel])
	require.Equal(t, source.Mounts, current.Mounts)
	require.Equal(t, mount.TypeBind, current.Mounts[0].Type)
	require.Equal(t, source.Config.Cmd, current.Config.Cmd)
	assertPort := webServerPublishedPort(t, source)
	require.Equal(t, assertPort, webServerPublishedPort(t, current))

	requireExternalWebServerDiscovery(t, client, name, assertPort, false)
	requireWebServerHTTP(t, env, assertPort)
	requireReattachedWebServerSidecar(t, docker, current, sidecar, strings.TrimPrefix(sidecar.Name, "/"))

	return current
}

func requireReattachedWebServerSidecar(
	t *testing.T, docker client.APIClient, root, previous container.InspectResponse, name string,
) {
	t.Helper()

	member, err := docker.ContainerInspect(t.Context(), name)
	require.NoError(t, err)
	require.True(t, member.State.Running)
	require.NotEqual(t, previous.State.StartedAt, member.State.StartedAt)
	gotLabels := maps.Clone(member.Config.Labels)
	delete(gotLabels, labels.CreatedWithVelezLabel)
	delete(gotLabels, labels.SuffixLabel)

	require.Equal(t, previous.Config.Labels, gotLabels)
	ref := member.HostConfig.NetworkMode.ConnectedContainer()
	joined, err := docker.ContainerInspect(t.Context(), ref)
	require.NoError(t, err)
	require.Equal(t, root.ID, joined.ID)
	require.Equal(t, "external config", execInContainer(t, docker, member.ID, "wget", "-qO-", "http://127.0.0.1"))
}

func requireExternalWebServerDiscovery(
	t *testing.T, client velez_api.WebServerAPIClient, name string, port uint32, isPending bool,
) {
	t.Helper()

	getReq := &velez_api.GetWebServer_Request{Name: name}
	got, err := client.GetWebServer(t.Context(), getReq)
	require.NoError(t, err)
	instance := got.GetInstance()
	require.Equal(t, name, instance.GetName())
	require.Equal(t, "running", instance.GetStatus())
	require.Equal(t, port, instance.GetHttpPort())
	require.Zero(t, instance.GetHttpsPort())
	require.Equal(t, isPending, instance.GetIsAdoptionPending())
	require.Equal(t, !isPending, instance.GetIsAdopted())

	listReq := &velez_api.ListWebServers_Request{}
	list, err := client.ListWebServers(t.Context(), listReq)
	require.NoError(t, err)
	require.True(t, slices.ContainsFunc(list.GetInstances(), func(item *velez_api.WebServer) bool {
		return item.GetName() == name && item.GetIsAdoptionPending() == isPending &&
			item.GetHttpPort() == port && item.GetStatus() == "running"
	}))
}

func requireWebServerTask(t *testing.T, env *TestEnvironment, entity, action string) {
	t.Helper()

	task := env.AwaitTask(t, entity, action)
	require.Equal(t, velez_api.TaskStatus_DONE, task.GetStatus(), task.GetError())
}

func webServerPublishedPort(t *testing.T, info container.InspectResponse) uint32 {
	t.Helper()

	bindings := info.NetworkSettings.Ports["80/tcp"]
	require.NotEmpty(t, bindings)
	port, err := strconv.ParseUint(bindings[0].HostPort, 10, 32)
	require.NoError(t, err)

	return uint32(port)
}

func (s *WebServerSuite) Test_OnboardClusterBinding() {
	t := s.T()
	t.Parallel()

	if s.plane.Mode != ModeCluster {
		t.Skip("requires cluster storage")
	}

	const name = "webserver-bound"
	env, _ := enableStatefullPgUnderDind(t, s.plane, name)
	docker := env.DockerClient()
	source, sidecar := startExternalWebServer(t, env, name, false)
	client := velez_api.NewWebServerAPIClient(env.grpcConn)

	req := &velez_api.OnboardWebServer_Request{ContainerName: name, RestartNow: true}
	registered, err := client.OnboardWebServer(t.Context(), req)
	require.NoError(t, err)
	requireWebServerTask(t, env, registered.GetEntityId(), registered.GetAction())
	requireExternalWebServerDiscovery(t, client, name, webServerPublishedPort(t, source), false)

	catalogReq := &velez_api.GetService_Request{Name: name}
	detail, err := env.ServiceApiClient().GetService(t.Context(), catalogReq)
	require.NoError(t, err)
	require.Contains(t, detail.GetVervService().GetLabels(), "service-webserver")

	dropReq := &velez_api.DropWebServer_Request{Name: name}
	dropped, err := client.DropWebServer(t.Context(), dropReq)
	require.NoError(t, err)
	requireWebServerTask(t, env, dropped.GetEntityId(), dropped.GetAction())

	getReq := &velez_api.GetWebServer_Request{Name: name}
	_, err = client.GetWebServer(t.Context(), getReq)
	require.ErrorContains(t, err, "WebServer not found")

	for _, previous := range []container.InspectResponse{source, sidecar} {
		current, inspectErr := docker.ContainerInspect(t.Context(), previous.ID)
		require.NoError(t, inspectErr)
		require.True(t, current.State.Running)
		require.Equal(t, previous.State.StartedAt, current.State.StartedAt)
		require.Equal(t, previous.Config.Labels, current.Config.Labels)
	}

	requireWebServerHTTP(t, env, webServerPublishedPort(t, source))
}

func (s *WebServerSuite) Test_AcmeCerts() {
	t := s.T()
	t.Parallel()

	name := "web-acme-" + string(s.plane.Mode)
	env := s.plane.NewEnvironment(t, WithContainerSuffix(name))
	containerName := name + "_" + name
	volumeName := name + "_conf"
	acmeVolumeName := name + "-acme"
	client := velez_api.NewWebServerAPIClient(env.grpcConn)
	removeWebServerFixtureOnCleanup(t, env, containerName, volumeName)

	docker := env.DockerClient()

	const (
		// The stub stands in for letsencrypt/pebble: the e2e DinD daemon
		// cannot pull letsencrypt/* images on this network (Docker Hub denies
		// the namespace), so the test runs a minimal in-repo ACME v2 stub.
		stubImage  = "python:3-alpine"
		stubPort   = "14000"
		acmeDomain = "acme-e2e.test"
	)

	ensureImagePresent(t, docker, stubImage)
	stubConfig := &container.Config{
		Image:  stubImage,
		Cmd:    []string{"python", "/stub/acme_stub.py", stubPort, "/tmp"},
		Labels: map[string]string{testCaseNameLabel: t.Name()},
	}
	stubHost := &container.HostConfig{}

	// The stub script is copied into the container: containers run inside the
	// DinD daemon, where host bind sources do not exist. It needs no
	// published port - the cron container reaches it over the DinD-internal
	// bridge address.
	stubName := "acme-stub-" + name
	stubCreated, err := docker.ContainerCreate(t.Context(), stubConfig, stubHost, nil, nil, stubName)
	require.NoError(t, err)
	t.Cleanup(func() {
		ctx := context.Background()
		opts := container.RemoveOptions{Force: true}
		for _, ref := range []string{stubName, stubCreated.ID} {
			_ = docker.ContainerRemove(ctx, ref, opts)
		}
	})

	copyAcmeStubIntoContainer(t, docker, stubCreated.ID)

	err = docker.ContainerStart(t.Context(), stubCreated.ID, container.StartOptions{})
	require.NoError(t, err)

	stubInfo, err := docker.ContainerInspect(t.Context(), stubCreated.ID)
	require.NoError(t, err)
	stubAddr := stubInfo.NetworkSettings.IPAddress
	require.NotEmpty(t, stubAddr)

	t.Cleanup(func() {
		_ = docker.VolumeRemove(context.Background(), acmeVolumeName, true)
	})

	// Unique ports: default 80/443 would collide with the parallel
	// Test_CreateAndDrop on the shared DinD daemon.
	httpPort := uint32(48080)
	httpsPort := uint32(48443)
	createReq := newWebServerFixtureRequest(name)
	createReq.HttpPort = &httpPort
	createReq.HttpsPort = &httpsPort

	created, err := client.CreateWebServer(t.Context(), createReq)
	require.NoError(t, err)
	requireWebServerTask(t, env, created.GetEntityId(), created.GetAction())

	before, err := docker.ContainerInspect(t.Context(), containerName)
	require.NoError(t, err)
	require.True(t, before.State.Running)

	enableReq := &velez_api.EnableAcmeCerts_Request{
		Name:    name,
		Domains: []string{acmeDomain},
		Email:   "e2e@acme-e2e.test",
		Server:  "https://" + stubAddr + ":" + stubPort + "/dir",
	}
	enabled, err := client.EnableAcmeCerts(t.Context(), enableReq)
	require.NoError(t, err)
	require.Equal(t, acmeVolumeName, enabled.GetCronName())

	cronClient := velez_api.NewCronAPIClient(env.grpcConn)
	listReq := &velez_api.ListCronJobs_Request{ServiceName: name}
	listed, err := cronClient.ListCronJobs(t.Context(), listReq)
	require.NoError(t, err)
	require.Len(t, listed.GetCronJobs(), 1)

	cronJob := listed.GetCronJobs()[0]
	require.Equal(t, acmeVolumeName, cronJob.GetName())
	require.Equal(t, "certbot/certbot", cronJob.GetImage())

	getCronReq := &velez_api.GetCronJob_Request{
		ServiceName: name, Environment: cronJob.GetEnvironment(), Name: acmeVolumeName,
	}

	var lastRun *velez_api.CronRun
	isOk := assert.Eventually(t, func() bool {
		got, getErr := cronClient.GetCronJob(t.Context(), getCronReq)
		if getErr != nil {
			return false
		}

		lastRun = got.GetCronJob().GetLastRun()

		return lastRun.GetStatus() == "ok"
	}, 4*time.Minute, 2*time.Second, "ACME cron run must reach ok")

	if !isOk {
		final, getErr := cronClient.GetCronJob(t.Context(), getCronReq)
		require.NoError(t, getErr)

		t.Fatalf("ACME cron run did not reach ok: last status=%q error=%q runs=%v",
			final.GetCronJob().GetLastRun().GetStatus(), final.GetCronJob().GetLastRun().GetError(), final.GetRuns())
	}

	require.Empty(t, lastRun.GetError(), "on_success reload hook must succeed")

	// Mount replacement must recreate the WebServer from its original image
	// (no commit/snapshot) and drop the backup container.
	after, err := docker.ContainerInspect(t.Context(), containerName)
	require.NoError(t, err)
	require.NotEqual(t, before.ID, after.ID)
	require.True(t, after.State.Running)
	require.Equal(t, webServerFixtureImage, after.Config.Image)
	require.NotContains(t, after.Config.Labels, "velez.onboarding.snapshot")

	_, err = docker.ContainerInspect(t.Context(), "velez-backup-"+before.ID)
	require.True(t, errdefs.IsNotFound(err), "backup container must be removed, got %v", err)

	confAttached := slices.ContainsFunc(after.Mounts, func(item container.MountPoint) bool {
		return item.Name == acmeVolumeName && item.Destination == "/etc/letsencrypt" && !item.RW
	})
	require.True(t, confAttached, "letsencrypt volume must be attached read-only, got %+v", after.Mounts)

	wwwAttached := slices.ContainsFunc(after.Mounts, func(item container.MountPoint) bool {
		return item.Name == acmeVolumeName && item.Destination == "/var/www/certbot" && !item.RW
	})
	require.True(t, wwwAttached, "webroot volume must be attached, got %+v", after.Mounts)

	// Issued cert material must be visible inside the WebServer via the shared volume.
	files := execInContainer(t, docker, after.ID, "ls", "/etc/letsencrypt/live")
	require.Contains(t, files, acmeDomain)
	execInContainer(t, docker, after.ID, "sh", "-c", "test -f /etc/letsencrypt/live/"+acmeDomain+"/fullchain.pem")
}

func copyAcmeStubIntoContainer(t *testing.T, docker client.APIClient, containerID string) {
	t.Helper()

	script, err := os.ReadFile(filepath.Join(testDataDir, "acme_stub.py"))
	require.NoError(t, err)

	var buf bytes.Buffer
	writer := tar.NewWriter(&buf)
	addTarFile(t, writer, "stub/acme_stub.py", script)
	err = writer.Close()
	require.NoError(t, err)

	err = docker.CopyToContainer(t.Context(), containerID, "/", &buf, container.CopyToContainerOptions{})
	require.NoError(t, err)
}

func (s *WebServerSuite) Test_Reload() {
	t := s.T()
	t.Parallel()

	name := "web-reload-" + string(s.plane.Mode)
	env := s.plane.NewEnvironment(t, WithContainerSuffix(name))
	containerName := name + "_" + name
	volumeName := name + "_conf"
	client := velez_api.NewWebServerAPIClient(env.grpcConn)
	removeWebServerFixtureOnCleanup(t, env, containerName, volumeName)

	httpPort := uint32(18080)
	httpsPort := uint32(18443)
	req := newWebServerFixtureRequest(name)
	req.HttpPort = &httpPort
	req.HttpsPort = &httpsPort
	created, err := client.CreateWebServer(t.Context(), req)
	require.NoError(t, err)
	createTask := env.AwaitTask(t, created.GetEntityId(), created.GetAction())
	require.Equal(t, velez_api.TaskStatus_DONE, createTask.GetStatus(), createTask.GetError())

	docker := env.DockerClient()
	before, err := docker.ContainerInspect(t.Context(), containerName)
	require.NoError(t, err)
	requireWebServerBody(t, env, httpPort, "/", "", "WebServer is running")

	site := `server { listen 80; server_name reload.test; location / { return 200 "reloaded-config"; } }`
	writeWebServerSite(t, docker, before.ID, site)

	reloadReq := &velez_api.ReloadWebServer_Request{Name: name}
	reloaded, err := client.ReloadWebServer(t.Context(), reloadReq)
	require.NoError(t, err)
	require.True(t, reloaded.GetIsReloaded())
	require.NotEmpty(t, reloaded.GetValidatorOutput())

	requireWebServerBody(t, env, httpPort, "/", "reload.test", "reloaded-config")

	after, err := docker.ContainerInspect(t.Context(), containerName)
	require.NoError(t, err)
	require.Equal(t, before.ID, after.ID)
	require.Equal(t, before.State.StartedAt, after.State.StartedAt)

	brokenSite := `server { listen 80; server_name reload.test; location / { return 200 "broken-config" } }`
	writeWebServerSite(t, docker, before.ID, brokenSite)

	_, err = client.ReloadWebServer(t.Context(), reloadReq)
	require.Error(t, err)
	require.ErrorContains(t, err, "nginx -t failed")

	requireWebServerBody(t, env, httpPort, "/", "reload.test", "reloaded-config")
}

func writeWebServerSite(t *testing.T, docker client.APIClient, containerID, content string) {
	t.Helper()

	encoded := base64.StdEncoding.EncodeToString([]byte(content))
	execInContainer(t, docker, containerID, "sh", "-c",
		"echo "+encoded+" | base64 -d > "+webServerSitesPath+"/reload.conf")
}

func requireWebServerBody(t *testing.T, env *TestEnvironment, port uint32, path, host, body string) {
	t.Helper()

	httpClient := env.DindHttpClient()
	httpClient.Timeout = 2 * time.Second
	address := "http://" + dindGatewayAddr(t, int(port)) + path

	require.Eventually(t, func() bool {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, address, nil)
		if err != nil {
			return false
		}

		if host != "" {
			req.Host = host
		}

		resp, err := httpClient.Do(req)
		if err != nil {
			return false
		}
		defer func() { _ = resp.Body.Close() }()

		payload, err := io.ReadAll(resp.Body)
		if err != nil {
			return false
		}

		return resp.StatusCode == http.StatusOK && strings.Contains(string(payload), body)
	}, 10*time.Second, 200*time.Millisecond)
}

func (s *WebServerSuite) Test_ConfigEditing() {
	t := s.T()
	t.Parallel()

	name := "web-config-" + string(s.plane.Mode)
	env := s.plane.NewEnvironment(t, WithContainerSuffix(name))
	containerName := name + "_" + name
	volumeName := name + "_conf"
	client := velez_api.NewWebServerAPIClient(env.grpcConn)
	removeWebServerFixtureOnCleanup(t, env, containerName, volumeName)

	httpPort := uint32(28080)
	httpsPort := uint32(28443)
	req := newWebServerFixtureRequest(name)
	req.HttpPort = &httpPort
	req.HttpsPort = &httpsPort
	created, err := client.CreateWebServer(t.Context(), req)
	require.NoError(t, err)
	requireWebServerTask(t, env, created.GetEntityId(), created.GetAction())

	requireFreshWebServerConfigs(t, client, name)

	getBaseReq := &velez_api.GetWebServerConfig_Request{Name: name, FileName: "nginx.conf"}
	base, err := client.GetWebServerConfig(t.Context(), getBaseReq)
	require.NoError(t, err)
	require.Contains(t, base.GetContent(), "worker_rlimit_nofile 4096")

	const siteName = "e2e-site.conf"
	site := `server { listen 80; server_name config.test; location / { return 200 "config-edited"; } }`
	createSiteReq := &velez_api.CreateWebServerSite_Request{Name: name, FileName: siteName, Content: site}
	createdSite, err := client.CreateWebServerSite(t.Context(), createSiteReq)
	require.NoError(t, err)
	require.True(t, createdSite.GetIsCreated())

	requireWebServerConfigEntry(t, client, name, siteName, false)

	getSiteReq := &velez_api.GetWebServerConfig_Request{Name: name, FileName: siteName}
	gotSite, err := client.GetWebServerConfig(t.Context(), getSiteReq)
	require.NoError(t, err)
	require.Equal(t, site, gotSite.GetContent())

	enableReq := &velez_api.SetWebServerSiteEnabled_Request{Name: name, FileName: siteName, IsEnabled: true}
	enabled, err := client.SetWebServerSiteEnabled(t.Context(), enableReq)
	require.NoError(t, err)
	require.True(t, enabled.GetIsEnabled())

	reloadReq := &velez_api.ReloadWebServer_Request{Name: name}
	_, err = client.ReloadWebServer(t.Context(), reloadReq)
	require.NoError(t, err)
	requireWebServerBody(t, env, httpPort, "/", "config.test", "config-edited")

	brokenSite := `server { listen 80; server_name config.test; location / { return 200 "broken-config" } }`
	putBrokenReq := &velez_api.PutWebServerConfig_Request{
		Name: name, FileName: siteName, Content: brokenSite,
		SaveMode: velez_api.WebServerConfigSaveMode_WEB_SERVER_CONFIG_SAVE_MODE_APPLY,
	}
	_, err = client.PutWebServerConfig(t.Context(), putBrokenReq)
	require.ErrorContains(t, err, "nginx -t failed")
	requireWebServerBody(t, env, httpPort, "/", "config.test", "config-edited")

	validatedSite := `server { listen 80; server_name config.test; location / { return 200 "config-validated"; } }`
	putValidateReq := &velez_api.PutWebServerConfig_Request{
		Name: name, FileName: siteName, Content: validatedSite,
		SaveMode: velez_api.WebServerConfigSaveMode_WEB_SERVER_CONFIG_SAVE_MODE_VALIDATE,
	}
	validated, err := client.PutWebServerConfig(t.Context(), putValidateReq)
	require.NoError(t, err)
	require.False(t, validated.GetIsSaved())
	require.NotEmpty(t, validated.GetValidatorOutput())
	requireWebServerBody(t, env, httpPort, "/", "config.test", "config-edited")

	putApplyReq := &velez_api.PutWebServerConfig_Request{
		Name: name, FileName: siteName, Content: validatedSite,
		SaveMode: velez_api.WebServerConfigSaveMode_WEB_SERVER_CONFIG_SAVE_MODE_APPLY,
	}
	applied, err := client.PutWebServerConfig(t.Context(), putApplyReq)
	require.NoError(t, err)
	require.True(t, applied.GetIsSaved())

	_, err = client.ReloadWebServer(t.Context(), reloadReq)
	require.NoError(t, err)
	requireWebServerBody(t, env, httpPort, "/", "config.test", "config-validated")

	disableReq := &velez_api.SetWebServerSiteEnabled_Request{Name: name, FileName: siteName, IsEnabled: false}
	disabled, err := client.SetWebServerSiteEnabled(t.Context(), disableReq)
	require.NoError(t, err)
	require.False(t, disabled.GetIsEnabled())

	_, err = client.ReloadWebServer(t.Context(), reloadReq)
	require.NoError(t, err)
	requireWebServerBody(t, env, httpPort, "/", "config.test", "WebServer is running")

	badNameReq := &velez_api.CreateWebServerSite_Request{Name: name, FileName: "../evil.conf", Content: site}
	_, err = client.CreateWebServerSite(t.Context(), badNameReq)
	require.Error(t, err)

	dupSiteReq := &velez_api.CreateWebServerSite_Request{Name: name, FileName: siteName, Content: site}
	_, err = client.CreateWebServerSite(t.Context(), dupSiteReq)
	require.ErrorContains(t, err, "already exists")

	putBaseReq := &velez_api.PutWebServerConfig_Request{
		Name: name, FileName: "nginx.conf", Content: "events {}",
		SaveMode: velez_api.WebServerConfigSaveMode_WEB_SERVER_CONFIG_SAVE_MODE_APPLY,
	}
	_, err = client.PutWebServerConfig(t.Context(), putBaseReq)
	require.ErrorContains(t, err, "read-only")
}

func requireFreshWebServerConfigs(t *testing.T, client velez_api.WebServerAPIClient, name string) {
	t.Helper()

	listReq := &velez_api.ListWebServerConfigs_Request{Name: name}
	listed, err := client.ListWebServerConfigs(t.Context(), listReq)
	require.NoError(t, err)

	files := listed.GetFiles()
	require.True(t, slices.ContainsFunc(files, func(f *velez_api.WebServerConfigFile) bool {
		return f.GetFileName() == "nginx.conf" && f.GetIsBase() && f.GetIsEnabled()
	}), "expected read-only base config in %v", files)
	require.True(t, slices.ContainsFunc(files, func(f *velez_api.WebServerConfigFile) bool {
		return f.GetFileName() == "_sample.conf" && !f.GetIsEnabled() && !f.GetIsBase()
	}), "expected disabled sample config in %v", files)
}

func requireWebServerConfigEntry(
	t *testing.T, client velez_api.WebServerAPIClient, name, fileName string, isEnabled bool,
) {
	t.Helper()

	listReq := &velez_api.ListWebServerConfigs_Request{Name: name}
	listed, err := client.ListWebServerConfigs(t.Context(), listReq)
	require.NoError(t, err)
	require.True(t, slices.ContainsFunc(listed.GetFiles(), func(f *velez_api.WebServerConfigFile) bool {
		return f.GetFileName() == fileName && f.GetIsEnabled() == isEnabled && !f.GetIsBase()
	}), "expected %s enabled=%v in %v", fileName, isEnabled, listed.GetFiles())
}

func (s *WebServerSuite) Test_ConfigEditingOnboarded() {
	t := s.T()
	t.Parallel()

	name := "web-cfg-onboard-" + string(s.plane.Mode)
	env := s.plane.NewEnvironment(t, WithContainerSuffix(name))
	source, _ := startExternalWebServer(t, env, name, false)
	client := velez_api.NewWebServerAPIClient(env.grpcConn)

	onboardReq := &velez_api.OnboardWebServer_Request{ContainerName: name, RestartNow: true}
	registered, err := client.OnboardWebServer(t.Context(), onboardReq)
	require.NoError(t, err)
	requireWebServerTask(t, env, registered.GetEntityId(), registered.GetAction())

	listReq := &velez_api.ListWebServerConfigs_Request{Name: name}
	listed, err := client.ListWebServerConfigs(t.Context(), listReq)
	require.NoError(t, err)
	require.True(t, slices.ContainsFunc(listed.GetFiles(), func(f *velez_api.WebServerConfigFile) bool {
		return f.GetFileName() == "default.conf" && f.GetIsEnabled()
	}), "expected external default.conf in %v", listed.GetFiles())
	require.True(t, slices.ContainsFunc(listed.GetFiles(), func(f *velez_api.WebServerConfigFile) bool {
		return f.GetFileName() == "nginx.conf" && f.GetIsBase()
	}), "expected base config in %v", listed.GetFiles())

	getReq := &velez_api.GetWebServerConfig_Request{Name: name, FileName: "default.conf"}
	got, err := client.GetWebServerConfig(t.Context(), getReq)
	require.NoError(t, err)
	require.Contains(t, got.GetContent(), "external config")

	edited := `server { listen 80; location / { return 200 "onboard-edited"; } }`
	putReq := &velez_api.PutWebServerConfig_Request{
		Name: name, FileName: "default.conf", Content: edited,
		SaveMode: velez_api.WebServerConfigSaveMode_WEB_SERVER_CONFIG_SAVE_MODE_APPLY,
	}
	put, err := client.PutWebServerConfig(t.Context(), putReq)
	require.NoError(t, err)
	require.True(t, put.GetIsSaved())

	reloadReq := &velez_api.ReloadWebServer_Request{Name: name}
	_, err = client.ReloadWebServer(t.Context(), reloadReq)
	require.NoError(t, err)
	requireWebServerBody(t, env, webServerPublishedPort(t, source), "/", "", "onboard-edited")
}
