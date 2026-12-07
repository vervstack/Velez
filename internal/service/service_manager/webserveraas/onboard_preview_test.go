package webserveraas

import (
	"testing"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/go-connections/nat"
	"github.com/stretchr/testify/require"

	pb "go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain/probes"
)

const (
	previewTestImage  = "nginx:latest"
	previewTestHealth = dockerHealthcheckShell
)

func TestOnboardPreviewBlocks(t *testing.T) {
	t.Parallel()

	info := container.InspectResponse{
		ContainerJSONBase: &container.ContainerJSONBase{ID: "abcdef123", Name: "/web", HostConfig: &container.HostConfig{
			PortBindings:  nat.PortMap{"80/tcp": {{HostPort: "8080"}}},
			RestartPolicy: container.RestartPolicy{Name: container.RestartPolicyAlways},
			Resources:     container.Resources{Memory: 1024},
		}},
		Config: &container.Config{
			Image: previewTestImage, Cmd: []string{"start-webserver"}, Entrypoint: []string{"/entry"},
			Env: []string{"A=B"}, Labels: map[string]string{"com.docker.compose.project": "site", "tsdproxy.enable": "true"},
		},
		Mounts: []container.MountPoint{
			{Type: mount.TypeBind, Source: "/tmp/config", Destination: "/etc/nginx"},
			{Type: mount.TypeVolume, Name: "data", Destination: "/data"},
		},
		NetworkSettings: &container.NetworkSettings{Networks: map[string]*network.EndpointSettings{"frontend": {}}},
	}
	sidecars := []container.Summary{{Names: []string{"/sidecar"}}}

	sidecars[0].HostConfig.NetworkMode = "container:abcdef123"

	tests := []struct {
		name     string
		stateful bool
		kind     string
		summary  string
		status   pb.OnboardPreviewStatus
		path     string
		jsonPath string
	}{
		{"image", false, "image", previewTestImage,
			pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_MAPPED, "app.image", "Config.Image"},
		{"port", false, "ports", "8080 -> 80/tcp",
			pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_MAPPED, "app.ports", `HostConfig.PortBindings."80/tcp"`},
		{"bind", false, "volumes", "/tmp/config:/etc/nginx",
			pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_KEPT_NOT_DECLARABLE, "", "Mounts"},
		{"volume", false, "volumes", "data:/data",
			pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_MAPPED, "app.volumes", "Mounts"},
		{"network", false, "networks", "frontend", pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_KEPT_NOT_DECLARABLE, "",
			`NetworkSettings.Networks."frontend"`},
		{"sidecar", false, "sidecars", "sidecar", pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_KEPT_NOT_DECLARABLE, "", ""},
		{"compose", false, "lifecycle", "Compose orchestration is not managed by onboarding",
			pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_UNSUPPORTED, "", `Config.Labels."com.docker.compose.project"`},
		{"cluster command", true, "command", "start-webserver",
			pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_UNSUPPORTED, "", "Config.Cmd"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			blocks := onboardPreviewBlocks(info, sidecars, tt.stateful)
			for _, block := range blocks {
				if block.GetKind() == tt.kind && block.GetSummary() == tt.summary {
					require.Equal(t, tt.status, block.GetStatus())
					require.Equal(t, tt.path, block.GetFieldPath())
					require.Equal(t, tt.jsonPath, block.GetContainerJsonPath())

					return
				}
			}

			t.Fatalf("block %s %q missing", tt.kind, tt.summary)
		})
	}
}

func TestPreviewExtraOptions(t *testing.T) {
	t.Parallel()

	pids := int64(50)
	info := container.InspectResponse{
		ContainerJSONBase: &container.ContainerJSONBase{HostConfig: &container.HostConfig{
			Resources: container.Resources{MemoryReservation: 512, PidsLimit: &pids},
		}},
		Config: &container.Config{Image: acmeNginx, Healthcheck: &container.HealthConfig{
			Test: []string{previewTestHealth, "curl localhost"}, Interval: time.Second * 5,
			Timeout: time.Second * 3, Retries: 2, StartPeriod: time.Second * 10,
		}},
		Mounts: []container.MountPoint{{Type: mount.TypeBind, Source: "/other", Destination: "/other", RW: false}},
	}

	for _, tc := range []struct {
		name     string
		stateful bool
		status   pb.OnboardPreviewStatus
	}{
		{"single node", false, pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_KEPT_NOT_DECLARABLE},
		{"cluster", true, pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_UNSUPPORTED},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			blocks := onboardPreviewBlocks(info, nil, tc.stateful)
			byTitle := make(map[string]*pb.OnboardPreviewBlock)

			for _, block := range blocks {
				byTitle[block.GetTitle()] = block
			}

			for _, title := range []string{"Mount options", "Healthcheck options", "MemoryReservation", "PidsLimit"} {
				require.Contains(t, byTitle, title)
				require.Equal(t, tc.status, byTitle[title].GetStatus())
			}

			require.Contains(t, byTitle["Mount options"].GetSummary(), "writable=false")
			require.Contains(t, byTitle["Healthcheck"].GetSummary(), "interval=5s, timeout=3s, retries=2")
			require.Contains(t, byTitle["Healthcheck options"].GetSummary(), "start period=10s")
			require.Equal(t, "512", byTitle["MemoryReservation"].GetSummary())
			require.Equal(t, "50", byTitle["PidsLimit"].GetSummary())
		})
	}
}

func TestOnboardPreviewTargetYaml(t *testing.T) {
	t.Parallel()

	info := container.InspectResponse{
		ContainerJSONBase: &container.ContainerJSONBase{Name: "/web", HostConfig: &container.HostConfig{
			PortBindings:  nat.PortMap{"80/tcp": {{HostPort: "8080"}}},
			RestartPolicy: container.RestartPolicy{Name: container.RestartPolicyAlways},
			Resources:     container.Resources{NanoCPUs: 5e8, Memory: 512 * (1 << 20)},
		}},
		Config: &container.Config{
			Image: previewTestImage, Cmd: []string{"nginx", "-g", "daemon off;"},
			Env: []string{"A=B"},
			Labels: map[string]string{
				"team": "core", "com.docker.compose.project": "site", probes.LivenessLabel: "old",
			},
		},
		Mounts: []container.MountPoint{
			{Type: mount.TypeBind, Source: "/tmp/config", Destination: "/etc/nginx"},
			{Type: mount.TypeVolume, Name: "data", Destination: "/data", RW: false},
		},
	}
	target := &pb.Probe_HttpTarget{Path: "/", ExpectedStatus: 200}
	req := &pb.GetOnboardPreview_Request{
		LivenessProbe: &pb.Probe{
			Type: pb.Probe_HTTP, IntervalSecond: 5, TimeoutSecond: 3, Retries: 12,
			Target: &pb.Probe_HttpTarget_{HttpTarget: target},
		},
	}

	yamlText, err := onboardPreviewTargetYaml(info, req, "web", "production")
	require.NoError(t, err)

	require.Contains(t, yamlText, `version: "1"`)
	require.Contains(t, yamlText, "name: web")
	require.Contains(t, yamlText, "environment: production")
	require.Contains(t, yamlText, "image: "+previewTestImage)
	require.Contains(t, yamlText, "command: nginx -g daemon off;")
	require.Contains(t, yamlText, "restart: always")
	require.Contains(t, yamlText, "A: B")
	require.Contains(t, yamlText, "team: core")
	// Declarable only: compose, tsdproxy and probe labels never reach the vervonomicon.
	require.NotContains(t, yamlText, "compose")
	require.NotContains(t, yamlText, "velez.probe")
	require.Contains(t, yamlText, "- port: 80")
	require.Contains(t, yamlText, "expose_to: 8080")
	require.Contains(t, yamlText, "- name: data")
	require.Contains(t, yamlText, "path: /data")
	require.Contains(t, yamlText, "is_read_only: true")
	// Bind mounts are kept on the container, not declarable - never in the target yaml.
	require.NotContains(t, yamlText, "/tmp/config")
	require.Contains(t, yamlText, "cpu: 0.5")
	require.Contains(t, yamlText, "ram_mb: 512")
	require.Contains(t, yamlText, "liveness_probe:")
	require.Contains(t, yamlText, "type: http")
	require.Contains(t, yamlText, "path: /")
	require.NotContains(t, yamlText, "readiness_probe:")
}
