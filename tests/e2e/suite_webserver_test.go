//go:build e2e_full

package e2e

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/containerd/errdefs"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/go-connections/nat"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain/labels"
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
