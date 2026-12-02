//go:build e2e_full

package e2e

import (
	"archive/tar"
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/go-connections/nat"
	"github.com/rs/zerolog/log"
	"github.com/stretchr/testify/require"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/clients/node_clients/docker"
	"go.vervstack.ru/Velez/internal/cluster/env"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

// sharedHeadscale is the single, process-wide real headscale container used
// by every WithStateVcnEnabled() TestEnvironment in this package. It is
// owned entirely by the test harness: the Velez app under test connects to
// it via headscale.Connect(url, key) (the "existing headscale" branch of
// verv_closed_network.SetupVcn), so nothing here needs a product change to
// the app's own LaunchHeadscale path. Torn down by TestMain (main_test.go)
// after every test finishes.
//
// Scope of what this fixture proves: real namespace CRUD, pre-auth-key
// issuance through the VcnApi RPCs and a real tailnet join of the tailscale
// sidecar, which dials this headscale through the configured login server URL.
var (
	sharedHeadscale         *sharedHeadscaleInstance
	initSharedHeadscaleOnce sync.Once
	errInitSharedHeadscale  error

	// headscaleAPIKeyPattern matches a headscale API key (prefix.secret)
	// inside the noisy multiplexed `docker exec` output. Both halves are
	// base64url, so '-' and '_' belong to the key: without them a key
	// containing one is truncated and the API answers 401.
	headscaleAPIKeyPattern = regexp.MustCompile(`[A-Za-z0-9_-]{6,}\.[A-Za-z0-9_-]{20,}`)

	//nolint:forbidigo // package-private test-infra sentinel, not shared/user-facing
	errHeadscaleNoBridgeAddress = rerrors.New("headscale has no address on the default bridge")
)

const (
	sharedHeadscaleContainerName = "e2e-shared-headscale"
	sharedHeadscaleImage         = "headscale/headscale:0.27.2-rc.1"
	defaultBridgeNetwork         = "bridge"
	sharedHeadscaleAPIPort       = "8080"
	sharedHeadscaleContainerPort = sharedHeadscaleAPIPort + "/tcp"

	headscaleConfigMode      = 0o644
	headscaleConfigDirMode   = 0o755
	headscaleAPIKeyTimeout   = 60 * time.Second
	headscaleAPIReadyTimeout = 60 * time.Second
	headscalePollInterval    = time.Second

	// headscaleReadyBodyLogCap bounds how much of a non-200 /api/v1/user
	// response body gets logged on timeout - enough to see a real error
	// message, not so much a pathological response floods the log.
	headscaleReadyBodyLogCap = 4 << 10

	// headscaleFixtureConfig is a minimal, self-contained headscale server
	// config: sqlite in an anonymous volume, the embedded DERP server
	// enabled (headscale refuses to start with an empty DERPMap), and no
	// external dependencies. server_url is a placeholder - tailscale sidecars
	// dial the login URL they are handed, not this one.
	headscaleFixtureConfig = `---
server_url: http://headscale.e2e:8080
listen_addr: 0.0.0.0:8080
metrics_listen_addr: 127.0.0.1:9090
noise:
  private_key_path: /var/lib/headscale/noise_private.key
prefixes:
  v4: 100.64.0.0/10
  v6: fd7a:115c:a1e0::/48
  allocation: sequential
derp:
  server:
    enabled: true
    region_id: 999
    region_code: local
    region_name: local
    stun_listen_addr: "0.0.0.0:3478"
    private_key_path: /var/lib/headscale/derp_private.key
  urls: []
  paths: []
  auto_update_enabled: false
database:
  type: sqlite
  sqlite:
    path: /var/lib/headscale/db.sqlite
log:
  level: info
  format: text
dns:
  magic_dns: false
  override_local_dns: false
  nameservers:
    global: []
unix_socket: /var/run/headscale/headscale.sock
`
)

// sharedHeadscaleInstance is a handle to the running fixture container.
type sharedHeadscaleInstance struct {
	docker *docker.Docker

	containerID string

	// apiURL is the gateway address of the port the fixture is pinned to inside
	// the DinD: the one Velez and, through the SOCKS5 proxy, the tests dial.
	apiURL string
	apiKey string

	// loginURL is the address a tailscale sidecar dials as its login server:
	// the fixture's IP on the DinD default bridge, where an environment's
	// service containers live (they have no name resolution for the verv
	// network the fixture is attached to).
	loginURL string
}

// getSharedHeadscale lazily creates the one headscale container shared by
// every WithStateVcnEnabled() TestEnvironment in this package, the first
// time any VPN test asks for it. Mirrors getSharedMatreshka's sync.Once
// pattern so -run filters that never touch VPN don't pay container spin-up
// cost.
func getSharedHeadscale(t *testing.T) *sharedHeadscaleInstance {
	t.Helper()

	initSharedHeadscaleOnce.Do(func() {
		sharedHeadscale, errInitSharedHeadscale = startHeadscaleFixture(
			context.Background(), sharedHeadscaleContainerName, dindHeadscalePort,
		)
	})

	require.NoError(t, errInitSharedHeadscale, "shared headscale fixture must come up")

	return sharedHeadscale
}

func startHeadscaleFixture(ctx context.Context, containerName string, port int) (*sharedHeadscaleInstance, error) {
	dockerClient, err := docker.NewClient(nil)
	if err != nil {
		return nil, rerrors.Wrap(err, "error creating docker client for headscale fixture")
	}

	api := dockerClient.Client()

	removeOpts := container.RemoveOptions{Force: true}

	// Drop a stale container from a crashed previous run before recreating.
	_ = api.ContainerRemove(ctx, containerName, removeOpts)

	gateway, err := dindGateway()
	if err != nil {
		return nil, rerrors.Wrap(err, "error resolving the dind gateway for the headscale fixture")
	}

	cfg := &container.Config{
		Image:        sharedHeadscaleImage,
		Hostname:     "headscale",
		Cmd:          []string{"serve"},
		ExposedPorts: nat.PortSet{sharedHeadscaleContainerPort: struct{}{}},
	}

	hostCfg := &container.HostConfig{
		PortBindings: nat.PortMap{
			sharedHeadscaleContainerPort: []nat.PortBinding{{HostPort: strconv.Itoa(port)}},
		},
	}

	netCfg := &network.NetworkingConfig{
		EndpointsConfig: map[string]*network.EndpointSettings{
			env.VervNetwork: {},
		},
	}

	created, err := api.ContainerCreate(ctx, cfg, hostCfg, netCfg, nil, containerName)
	if err != nil {
		return nil, rerrors.Wrap(err, "error creating headscale container")
	}

	err = api.CopyToContainer(ctx, created.ID, "/etc", headscaleConfigTar(), container.CopyToContainerOptions{})
	if err != nil {
		return nil, rerrors.Wrap(err, "error copying headscale config into container")
	}

	err = api.NetworkConnect(ctx, defaultBridgeNetwork, created.ID, nil)
	if err != nil {
		return nil, rerrors.Wrap(err, "error connecting headscale container to the default bridge")
	}

	err = api.ContainerStart(ctx, created.ID, container.StartOptions{})
	if err != nil {
		return nil, rerrors.Wrap(err, "error starting headscale container")
	}

	instance := &sharedHeadscaleInstance{
		docker:      dockerClient,
		containerID: created.ID,
		apiURL:      "http://" + net.JoinHostPort(gateway, strconv.Itoa(port)),
	}

	instance.loginURL, err = instance.bridgeLoginURL(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err, "error resolving headscale login url")
	}

	instance.apiKey, err = instance.awaitAPIKey(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err, "error waiting for headscale api key")
	}

	err = instance.awaitAPIReady(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err, "error waiting for headscale api")
	}

	return instance, nil
}

func (i *sharedHeadscaleInstance) bridgeLoginURL(ctx context.Context) (string, error) {
	inspected, err := i.docker.Client().ContainerInspect(ctx, i.containerID)
	if err != nil {
		return "", rerrors.Wrap(err, "error inspecting headscale container")
	}

	bridge, ok := inspected.NetworkSettings.Networks[defaultBridgeNetwork]
	if !ok || bridge.IPAddress == "" {
		return "", errHeadscaleNoBridgeAddress
	}

	return "http://" + bridge.IPAddress + ":" + sharedHeadscaleAPIPort, nil
}

// awaitAPIKey polls `headscale apikey create` until headscale has finished
// booting and hands back a key. Mirrors the app's own
// headscale.issueNewAPIKey exec.
func (i *sharedHeadscaleInstance) awaitAPIKey(ctx context.Context) (string, error) {
	execCfg := container.ExecOptions{
		Cmd:          []string{"headscale", "apikey", "create"},
		Env:          []string{"HEADSCALE_LOG_FORMAT=text", "NO_COLOR=1"},
		AttachStdout: true,
	}

	deadline := time.Now().Add(headscaleAPIKeyTimeout)

	var lastErr error

	for time.Now().Before(deadline) {
		out, err := i.docker.Exec(ctx, i.containerID, execCfg)
		if err != nil {
			lastErr = rerrors.Wrap(err, "error exec-ing headscale apikey create")

			time.Sleep(headscalePollInterval)

			continue
		}

		key := headscaleAPIKeyPattern.FindString(string(out))
		if key != "" {
			return key, nil
		}

		lastErr = user_errors.New("headscale apikey output had no key: " + strings.TrimSpace(string(out)))

		time.Sleep(headscalePollInterval)
	}

	return "", lastErr
}

// awaitAPIReady confirms the HTTP API is reachable from this process at the
// bootstrap-host address the Velez app will use. On timeout it logs the last
// non-200 response's status and body: this poll flaked once in CI (a
// persistent 401 for the whole window, gone on an immediate rerun) without
// enough information to root-cause it, so the next occurrence needs a body
// to look at instead of just a status code.
func (i *sharedHeadscaleInstance) awaitAPIReady(ctx context.Context) error {
	deadline := time.Now().Add(headscaleAPIReadyTimeout)

	var (
		lastErr    error
		lastStatus string
		lastBody   string
	)

	for time.Now().Before(deadline) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, i.apiURL+"/api/v1/user", nil)
		if err != nil {
			return rerrors.Wrap(err, "error building headscale readiness request")
		}

		req.Header.Set("Authorization", "Bearer "+i.apiKey)

		resp, err := dindHttpClient().Do(req)
		if err != nil {
			lastErr = rerrors.Wrap(err, "error calling headscale api")

			time.Sleep(headscalePollInterval)

			continue
		}

		body, _ := io.ReadAll(io.LimitReader(resp.Body, headscaleReadyBodyLogCap))

		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()

		if resp.StatusCode == http.StatusOK {
			return nil
		}

		lastStatus = resp.Status
		lastBody = string(body)
		lastErr = user_errors.New("headscale /api/v1/user returned " + resp.Status)

		time.Sleep(headscalePollInterval)
	}

	if lastStatus != "" {
		log.Error().
			Str("status", lastStatus).
			Str("body", lastBody).
			Dur("timeout", headscaleAPIReadyTimeout).
			Msg("headscale readiness check timed out")
	}

	return lastErr
}

// nodeRegistered reports whether a node with the given hostname has joined
// the fixture headscale.
func (i *sharedHeadscaleInstance) nodeRegistered(ctx context.Context, hostname string) bool {
	execCfg := container.ExecOptions{
		Cmd:          []string{"headscale", "nodes", "list"},
		Env:          []string{"HEADSCALE_LOG_FORMAT=text", "NO_COLOR=1"},
		AttachStdout: true,
	}

	out, err := i.docker.Exec(ctx, i.containerID, execCfg)
	if err != nil {
		return false
	}

	return strings.Contains(string(out), hostname)
}

func (i *sharedHeadscaleInstance) stop() {
	if i == nil {
		return
	}

	removeOpts := container.RemoveOptions{Force: true, RemoveVolumes: true}

	err := i.docker.Client().ContainerRemove(context.Background(), i.containerID, removeOpts)
	if err != nil {
		log.Error().Err(err).Msg("error removing shared headscale container")
	}
}

// stopSharedHeadscale is main_test.go's teardown hook into this file - see
// shared_headscale_stub.go for the no-op used when this file is tagged out.
func stopSharedHeadscale() {
	sharedHeadscale.stop()
}

// headscaleConfigTar builds a tar rooted at /etc (the CopyToContainer dst):
// a headscale/ dir entry plus headscale/config.yaml, so the mount point the
// image lacks is created along with the file.
func headscaleConfigTar() io.Reader {
	buf := &bytes.Buffer{}
	tw := tar.NewWriter(buf)

	dirHdr := &tar.Header{
		Name:     "headscale/",
		Mode:     headscaleConfigDirMode,
		Typeflag: tar.TypeDir,
	}

	_ = tw.WriteHeader(dirHdr)

	fileHdr := &tar.Header{
		Name: "headscale/config.yaml",
		Mode: headscaleConfigMode,
		Size: int64(len(headscaleFixtureConfig)),
	}

	_ = tw.WriteHeader(fileHdr)
	_, _ = tw.Write([]byte(headscaleFixtureConfig))
	_ = tw.Close()

	return bytes.NewReader(buf.Bytes())
}
