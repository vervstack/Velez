//go:build e2e_full

package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/filters"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/go-connections/nat"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
	goproto "google.golang.org/protobuf/proto"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
)

const (
	couchdbFixtureImage = "couchdb:3.5.1"
	couchdbFixtureUser  = "admin"
	couchdbFixturePass  = "e2e-couchdb-pass"
	couchdbMarkerDb     = "haproxy_marker"
)

type HaproxyCouchdbSuite struct {
	suite.Suite

	plane Plane
}

//nolint:tparallel // The suite method runs under RunPlaneSuite like HaproxyBalancerSuite.
func Test_HaproxyCouchdb(t *testing.T) {
	t.Parallel()

	RunPlaneSuite(t, Planes, func(plane Plane) suite.TestingSuite {
		return &HaproxyCouchdbSuite{plane: plane}
	})
}

func (s *HaproxyCouchdbSuite) Test_RoutesFailsOverAndSwitchesCouchdb() {
	t := s.T()

	env := s.plane.NewEnvironment(t)
	suffix := uuid.NewString()[:8]
	netName := "e2e-haproxy-cdb-" + suffix

	dockerClient := env.DockerClient()
	ctx := t.Context()

	ensureImagePresent(t, dockerClient, couchdbFixtureImage)

	netResp, err := dockerClient.NetworkCreate(ctx, netName, network.CreateOptions{})
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = dockerClient.NetworkRemove(ctx, netResp.ID)
	})

	portA := startCouchdbFixture(t, env, netResp.ID, "e2e-cdb-a-"+suffix, "couch-a")
	nameB := "e2e-cdb-b-" + suffix
	portB := startCouchdbFixture(t, env, netResp.ID, nameB, "couch-b")
	seedCouchdbMarker(t, env, portA, "A")
	seedCouchdbMarker(t, env, portB, "B")

	name := "e2e-haproxy-cdb"
	port := lastAvailableHaproxyPort(t, env)

	backends := []*velez_api.CouchdbBackend{
		newCouchdbEndpointBackend("couch-a", "couch-a", velez_api.CouchdbBackend_PRIMARY, netName),
		newCouchdbEndpointBackend("couch-b", "couch-b", velez_api.CouchdbBackend_BACKUP, netName),
	}
	req := &velez_api.CreateHaproxyInstance_Request{
		Name:            name,
		Engine:          velez_api.HaproxyEngine_HAPROXY_ENGINE_COUCHDB,
		Port:            &port,
		PublishPort:     goproto.Bool(true),
		CouchdbBackends: backends,
	}

	instance := createHaproxyRequestAndAwait(t, env, req)
	require.Equal(t, velez_api.HaproxyEngine_HAPROXY_ENGINE_COUCHDB, instance.GetEngine())
	require.Equal(t, []string{"couch-a", "couch-b"}, instance.GetCouchdbBackendNames())
	require.Equal(t, "couch-a", instance.GetActiveCouchdbBackend())
	require.Empty(t, instance.GetMasterPgInstance())

	requireCouchdbMarker(t, env, port, "A")

	beforeId := haproxyContainerId(t, env, domain.HaproxyServiceName(name))

	selectReq := &velez_api.SelectHaproxyMaster_Request{Name: name, CouchdbBackendName: "couch-b"}
	selectResp, err := env.HaproxyClient().SelectHaproxyMaster(ctx, selectReq)
	require.NoError(t, err)
	task := env.AwaitTask(t, selectResp.GetEntityId(), selectResp.GetAction())
	require.Equal(t, velez_api.TaskStatus_DONE, task.GetStatus(), task.GetError())

	requireCouchdbMarker(t, env, port, "B")
	require.Equal(t, beforeId, haproxyContainerId(t, env, domain.HaproxyServiceName(name)))

	stopOpts := container.StopOptions{}
	err = dockerClient.ContainerStop(ctx, nameB, stopOpts)
	require.NoError(t, err)

	require.Eventually(t, func() bool {
		origin, ok := tryCouchdbMarker(t, env, port)
		return ok && origin == "A"
	}, 30*time.Second, 500*time.Millisecond, "expected HAProxy httpchk to fail over to backup couch-a")

	dropHaproxyAndAwait(t, env, name)
}

func newCouchdbEndpointBackend(
	name, host string, role velez_api.CouchdbBackend_Role, netName string,
) *velez_api.CouchdbBackend {
	endpoint := &velez_api.HaproxyConnectionTarget_Endpoint{Host: host, Port: domain.HaproxyDefaultCouchdbPort}
	target := &velez_api.HaproxyConnectionTarget{DockerNetwork: &netName}
	backend := &velez_api.CouchdbBackend{
		Name:             name,
		Source:           &velez_api.CouchdbBackend_Endpoint{Endpoint: endpoint},
		Role:             role,
		ConnectionTarget: target,
	}

	return backend
}

func lastAvailableHaproxyPort(t *testing.T, env *TestEnvironment) uint32 {
	t.Helper()

	available := env.Cfg.Environment.AvailablePorts
	require.NotEmpty(t, available)

	return uint32(available[len(available)-1])
}

func startCouchdbFixture(t *testing.T, env *TestEnvironment, netId, name, alias string) uint32 {
	t.Helper()

	dockerClient := env.DockerClient()
	ctx := t.Context()
	couchPort := nat.Port("5984/tcp")

	config := &container.Config{
		Image:        couchdbFixtureImage,
		Env:          []string{"COUCHDB_USER=" + couchdbFixtureUser, "COUCHDB_PASSWORD=" + couchdbFixturePass},
		ExposedPorts: nat.PortSet{couchPort: {}},
	}
	hostConfig := &container.HostConfig{
		PortBindings: nat.PortMap{couchPort: {{HostPort: "0"}}},
	}
	aliasList := []string{alias}
	endpoints := map[string]*network.EndpointSettings{
		netId: {Aliases: aliasList},
	}
	netConfig := &network.NetworkingConfig{EndpointsConfig: endpoints}

	created, err := dockerClient.ContainerCreate(ctx, config, hostConfig, netConfig, nil, name)
	require.NoError(t, err)
	t.Cleanup(func() {
		removeOpts := container.RemoveOptions{Force: true}
		_ = dockerClient.ContainerRemove(ctx, created.ID, removeOpts)
	})

	startOpts := container.StartOptions{}
	err = dockerClient.ContainerStart(ctx, created.ID, startOpts)
	require.NoError(t, err)

	inspect, err := dockerClient.ContainerInspect(ctx, created.ID)
	require.NoError(t, err)
	bindings := inspect.NetworkSettings.Ports[couchPort]
	require.NotEmpty(t, bindings)
	published, err := strconv.ParseUint(bindings[0].HostPort, 10, 16)
	require.NoError(t, err)
	hostPort := uint32(published)

	require.Eventually(t, func() bool {
		req, reqErr := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("http://%s/_up", dindGatewayAddr(t, int(hostPort))), nil)
		if reqErr != nil {
			return false
		}
		resp, doErr := env.DindHttpClient().Do(req)
		if doErr != nil {
			return false
		}
		defer resp.Body.Close()
		_, _ = io.Copy(io.Discard, resp.Body)

		return resp.StatusCode == http.StatusOK
	}, 60*time.Second, time.Second, "CouchDB fixture did not become healthy")

	return hostPort
}

func seedCouchdbMarker(t *testing.T, env *TestEnvironment, port uint32, origin string) {
	t.Helper()

	client := env.DindHttpClient()
	base := fmt.Sprintf("http://%s/%s", dindGatewayAddr(t, int(port)), couchdbMarkerDb)
	ctx := t.Context()

	putDb, err := http.NewRequestWithContext(ctx, http.MethodPut, base, nil)
	require.NoError(t, err)
	putDb.SetBasicAuth(couchdbFixtureUser, couchdbFixturePass)
	resp, err := client.Do(putDb)
	require.NoError(t, err)
	_ = resp.Body.Close()

	doc := map[string]string{"origin": origin}
	body, err := json.Marshal(doc)
	require.NoError(t, err)

	putDoc, err := http.NewRequestWithContext(ctx, http.MethodPut, base+"/marker", bytes.NewReader(body))
	require.NoError(t, err)
	putDoc.SetBasicAuth(couchdbFixtureUser, couchdbFixturePass)
	putDoc.Header.Set("Content-Type", "application/json")
	resp, err = client.Do(putDoc)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Contains(t, []int{http.StatusOK, http.StatusCreated, http.StatusAccepted}, resp.StatusCode)
}

func tryCouchdbMarker(t *testing.T, env *TestEnvironment, port uint32) (string, bool) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		fmt.Sprintf("http://%s/%s/marker", dindGatewayAddr(t, int(port)), couchdbMarkerDb), nil)
	if err != nil {
		return "", false
	}
	req.SetBasicAuth(couchdbFixtureUser, couchdbFixturePass)

	resp, err := env.DindHttpClient().Do(req)
	if err != nil {
		return "", false
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, resp.Body)
		return "", false
	}

	var doc map[string]string
	if jsonErr := json.NewDecoder(resp.Body).Decode(&doc); jsonErr != nil {
		return "", false
	}

	return doc["origin"], true
}

func requireCouchdbMarker(t *testing.T, env *TestEnvironment, port uint32, want string) {
	t.Helper()

	require.Eventually(t, func() bool {
		got, ok := tryCouchdbMarker(t, env, port)
		return ok && got == want
	}, 30*time.Second, 500*time.Millisecond)
}

func haproxyContainerId(t *testing.T, env *TestEnvironment, serviceName string) string {
	t.Helper()

	args := filters.NewArgs()
	args.Add("label", labels.VervServiceLabel+"="+serviceName)
	listOpts := container.ListOptions{Filters: args}

	containers, err := env.DockerClient().ContainerList(t.Context(), listOpts)
	require.NoError(t, err)
	require.NotEmpty(t, containers)
	require.Contains(t, containers[0].Labels, labels.HaproxyInstanceLabel)

	return containers[0].ID
}
