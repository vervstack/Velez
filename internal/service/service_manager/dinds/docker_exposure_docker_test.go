package dinds

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/api/types/mount"
	"github.com/docker/docker/client"
	"github.com/docker/go-connections/nat"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/clients/node_clients/docker/dockerutils/parser"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service/dindsupport"
	"go.vervstack.ru/Velez/internal/service/secrets"
	secretsstorage "go.vervstack.ru/Velez/internal/storage/secrets"
)

const (
	testBindHostIP = "0.0.0.0"
)

func Test_DindMTLSExposure_RealDocker(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	require.NoError(t, err)
	t.Cleanup(func() { _ = cli.Close() })

	_, err = cli.Ping(ctx)
	if err != nil {
		t.Skipf("docker daemon is unreachable: %v", err)
	}

	name := "dind-mtls-it-" + uuid.NewString()[:8]
	socketPort := freeHostTCPPort(t)
	innerPort := freeHostTCPPort(t)
	dataVolume := domain.DindDataVolumeName(name)
	certsVolume := domain.DindCertsVolumeName(name)

	t.Cleanup(func() {
		cleanupCtx := context.Background()

		_ = cli.ContainerRemove(cleanupCtx, name, container.RemoveOptions{Force: true})
		_ = cli.VolumeRemove(cleanupCtx, dataVolume, true)
		_ = cli.VolumeRemove(cleanupCtx, certsVolume, true)
	})

	ensureImagePulled(ctx, t, cli, domain.DindImage)

	resolver := container_runtime.NewResolver(cli, "", nil, nil)
	rt, err := resolver.Runtime(ctx, "")
	require.NoError(t, err)

	store := secrets.NewForStorage(secretsstorage.NewStatic())
	pki, err := dindsupport.PutOrLoadPKI(ctx, store, name, nil, false)
	require.NoError(t, err)

	err = dindsupport.MaterializeCertsVolume(ctx, rt, store, name)
	require.NoError(t, err)

	innerPortProto := fmt.Sprintf("%d/tcp", innerPort)
	portBindings := nat.PortMap{
		nat.Port("2375/tcp"):     {{HostIP: testBindHostIP, HostPort: strconv.Itoa(int(socketPort))}},
		nat.Port(innerPortProto): {{HostIP: testBindHostIP, HostPort: strconv.Itoa(int(innerPort))}},
	}
	mounts := []mount.Mount{
		{Type: mount.TypeVolume, Source: dataVolume, Target: domain.DindDataVolumePath},
		{Type: mount.TypeVolume, Source: certsVolume, Target: "/etc/docker/certs"},
	}
	cmdStr := domain.DindMTLSDaemonCommand
	cfg := &container.Config{
		Image: domain.DindImage,
		Env:   []string{"DOCKER_TLS_CERTDIR="},
		Cmd:   parser.FromCommand(&cmdStr),
		Labels: map[string]string{
			labels.DindInstanceLabel:       "true",
			labels.DindSocketExposedLabel:  "true",
			labels.DindSocketHostPortLabel: strconv.Itoa(int(socketPort)),
			labels.DindPortRangesLabel:     strconv.Itoa(int(innerPort)),
		},
	}
	hostCfg := &container.HostConfig{
		Privileged:   true,
		Mounts:       mounts,
		PortBindings: portBindings,
	}
	createReq := container_runtime.ContainerCreateRequest{
		Config:        &container_runtime.ContainerConfig{Config: cfg},
		HostConfig:    &container_runtime.HostConfig{HostConfig: hostCfg},
		ContainerName: name,
	}

	created, err := rt.ContainerCreate(ctx, createReq)
	require.NoError(t, err)

	err = rt.Start(ctx, created.ID)
	require.NoError(t, err)

	certDir := t.TempDir()
	caPath := filepath.Join(certDir, "ca.pem")
	certPath := filepath.Join(certDir, "cert.pem")
	keyPath := filepath.Join(certDir, "key.pem")

	require.NoError(t, os.WriteFile(caPath, []byte(pki.CACertPEM), 0o600))
	require.NoError(t, os.WriteFile(certPath, []byte(pki.ClientCertPEM), 0o600))
	require.NoError(t, os.WriteFile(keyPath, []byte(pki.ClientKeyPEM), 0o600))

	hostAddr := "tcp://127.0.0.1:" + strconv.Itoa(int(socketPort))
	mtlsClient, err := client.NewClientWithOpts(
		client.WithHost(hostAddr),
		client.WithTLSClientConfig(caPath, certPath, keyPath),
		client.WithAPIVersionNegotiation(),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = mtlsClient.Close() })

	require.Eventually(t, func() bool {
		_, pingErr := mtlsClient.Ping(ctx)

		return pingErr == nil
	}, 90*time.Second, time.Second, "mTLS dockerd must become ready and accept client certs")

	plainClient, err := client.NewClientWithOpts(
		client.WithHost(hostAddr),
		client.WithAPIVersionNegotiation(),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = plainClient.Close() })

	_, err = plainClient.Ping(ctx)
	require.Error(t, err, "plaintext client must not access an mTLS-enabled DinD socket")

	rootPool := x509.NewCertPool()
	require.True(t, rootPool.AppendCertsFromPEM([]byte(pki.CACertPEM)))

	noClientCertTransport := &http.Transport{
		Proxy:           nil,
		TLSClientConfig: &tls.Config{RootCAs: rootPool, MinVersion: tls.VersionTLS12},
	}

	defer noClientCertTransport.CloseIdleConnections()

	noCertClient := &http.Client{Transport: noClientCertTransport, Timeout: 5 * time.Second}

	noCertURL := "https://127.0.0.1:" + strconv.Itoa(int(socketPort)) + "/version"
	noCertReq, reqErr := http.NewRequestWithContext(ctx, http.MethodGet, noCertURL, nil)
	require.NoError(t, reqErr)

	respWithoutCert, err := noCertClient.Do(noCertReq)
	if err == nil {
		_ = respWithoutCert.Body.Close()
		require.NotEqual(t, http.StatusOK, respWithoutCert.StatusCode, "client without a cert must be rejected")
	}

	ensureImagePulled(ctx, t, mtlsClient, "nginx:alpine")

	innerID := runInnerHTTPServer(ctx, t, mtlsClient, innerPort)

	innerInspect, err := mtlsClient.ContainerInspect(ctx, innerID)
	require.NoError(t, err)
	require.True(t, innerInspect.State.Running)
	requireInnerPortBound(t, innerInspect.HostConfig.PortBindings, "80/tcp", innerPort)

	outerInspect, err := cli.ContainerInspect(ctx, name)
	require.NoError(t, err)
	requireInnerPortBound(t, outerInspect.HostConfig.PortBindings, "2375/tcp", socketPort)
	requireInnerPortBound(t, outerInspect.HostConfig.PortBindings, innerPortProto, innerPort)

	svc := New(nil, nil, nil, nil, store, resolver)
	innerList, err := svc.ListDindContainers(ctx, name, "")
	require.NoError(t, err)

	found := false

	for _, item := range innerList {
		if strings.Contains(item.GetImage(), "nginx") && strings.Contains(item.GetName(), "inner-web") {
			found = true
		}
	}

	require.True(t, found, "ListDindContainers must list the inner container; got %+v", innerList)
}

func ensureImagePulled(ctx context.Context, t *testing.T, cli *client.Client, ref string) {
	t.Helper()

	_, err := cli.ImageInspect(ctx, ref)
	if err == nil {
		return
	}

	rc, err := cli.ImagePull(ctx, ref, image.PullOptions{})
	require.NoError(t, err)

	_, copyErr := io.Copy(io.Discard, rc)
	closeErr := rc.Close()

	require.NoError(t, copyErr)
	require.NoError(t, closeErr)
}

func freeHostTCPPort(t *testing.T) uint32 {
	t.Helper()

	var lc net.ListenConfig

	ln, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	addr, isTCP := ln.Addr().(*net.TCPAddr)
	require.True(t, isTCP)

	port := addr.Port

	require.NoError(t, ln.Close())

	return uint32(port)
}

func requireInnerPortBound(t *testing.T, bindings nat.PortMap, key string, hostPort uint32) {
	t.Helper()

	var found bool

	for _, b := range bindings[nat.Port(key)] {
		if b.HostPort == strconv.Itoa(int(hostPort)) {
			found = true
		}
	}

	require.True(t, found, "expected %s bound to host port %d, got %v", key, hostPort, bindings)
}

func runInnerHTTPServer(ctx context.Context, t *testing.T, innerCli *client.Client, port uint32) string {
	t.Helper()

	innerName := "inner-web-" + uuid.NewString()[:8]
	portBindings := nat.PortMap{
		nat.Port("80/tcp"): {{HostIP: testBindHostIP, HostPort: strconv.Itoa(int(port))}},
	}
	cfg := &container.Config{
		Image: "nginx:alpine",
	}
	hostCfg := &container.HostConfig{
		PortBindings: portBindings,
	}

	created, err := innerCli.ContainerCreate(ctx, cfg, hostCfg, nil, nil, innerName)
	require.NoError(t, err)

	t.Cleanup(func() {
		_ = innerCli.ContainerRemove(context.Background(), created.ID, container.RemoveOptions{Force: true})
	})

	err = innerCli.ContainerStart(ctx, created.ID, container.StartOptions{})
	require.NoError(t, err)

	return created.ID
}
