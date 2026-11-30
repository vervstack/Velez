package jobs

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	"go.redsock.ru/toolbox"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
	"go.vervstack.ru/Velez/tests/test_helper"
)

func Test_WebServerDescriptor_UsesDefaults(t *testing.T) {
	t.Parallel()

	req := &velez_api.CreateWebServer_Request{Name: "TestDefault"}

	descriptor, err := webServerDescriptor(req)
	require.NoError(t, err)

	app := descriptor.Deployment.App
	require.Equal(t, "nginx:1.31.2", app.Image)
	require.Len(t, app.Ports, 2)
	require.Equal(t, 80, app.Ports[0].ExposeTo)
	require.Equal(t, 443, app.Ports[1].ExposeTo)
}

func Test_WebServerDescriptor_UsesPublishedPortsAndConfigMounts(t *testing.T) {
	t.Parallel()

	req := &velez_api.CreateWebServer_Request{
		Name:      "TestWeb",
		Image:     toolbox.ToPtr("nginx:alpine"),
		HttpPort:  toolbox.ToPtr(uint32(18_080)),
		HttpsPort: toolbox.ToPtr(uint32(18_443)),
	}

	descriptor, err := webServerDescriptor(req)
	require.NoError(t, err)

	app := descriptor.Deployment.App
	require.Equal(t, req.GetName(), descriptor.Index.Service.Name)
	require.Equal(t, req.GetImage(), app.Image)
	require.Equal(t, verv.RestartPolicyAlways, app.Restart)

	expectedPorts := []verv.Port{
		{Port: domain.WebServerHTTPPort, ExposeTo: int(req.GetHttpPort()), Protocol: verv.ProtocolTcp},
		{Port: domain.WebServerHTTPSPort, ExposeTo: int(req.GetHttpsPort()), Protocol: verv.ProtocolTcp},
	}
	require.Equal(t, expectedPorts, app.Ports)

	volumeName := domain.WebServerConfigVolumeName(req.GetName())
	expectedVolumes := []verv.VolumeMount{
		{Name: volumeName, Path: domain.WebServerConfigDir},
		{Name: volumeName, Path: domain.WebServerConfigPath, Subpath: domain.WebServerConfigFile, IsReadOnly: true},
	}
	require.Equal(t, expectedVolumes, app.Volumes)
}

func Test_WebServerTask_RoundTripsRequestAndBaseline(t *testing.T) {
	t.Parallel()

	req := &velez_api.CreateWebServer_Request{
		Name:        "TestWeb",
		Image:       toolbox.ToPtr("nginx:alpine"),
		HttpPort:    toolbox.ToPtr(uint32(18_080)),
		HttpsPort:   toolbox.ToPtr(uint32(18_443)),
		Environment: toolbox.ToPtr("STAGE"),
	}
	payload := &velez_api.CreateWebServerTaskPayload{Request: req}
	payload.SetDeployBaselineTaskId(0)

	data, err := json.Marshal(payload)
	require.NoError(t, err)

	var restored velez_api.CreateWebServerTaskPayload

	err = json.Unmarshal(data, &restored)
	require.NoError(t, err)
	require.Equal(t, req, restored.GetRequest())
	require.True(t, restored.HasDeployBaselineTaskId())
}

func Test_WebServerConfig_SeedsRealVolume(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	cli := test_helper.NewRealDockerAPI(t)
	resolver := container_runtime.NewResolver(cli, cli.DaemonHost(), nil, nil)
	runtime, err := resolver.Runtime(ctx, "")
	require.NoError(t, err)

	name := test_helper.UniqueName(t, "web_config")
	options := container_runtime.EnsureVolumeRequest{
		Name: name,
		Labels: map[string]string{
			labels.VervServiceLabel: name,
			labels.SuffixLabel:      "",
		},
	}

	err = runtime.EnsureVolume(ctx, options)
	require.NoError(t, err)

	t.Cleanup(func() {
		require.NoError(t, runtime.RemoveVolume(context.WithoutCancel(ctx), name))
	})

	err = seedWebServerVolume(ctx, runtime, name)
	require.NoError(t, err)

	err = seedWebServerVolume(ctx, runtime, name)
	require.NoError(t, err)

	info, err := cli.VolumeInspect(ctx, name)
	require.NoError(t, err)
	require.Equal(t, options.Labels, info.Labels)
}
