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
			Image: "nginx:latest", Cmd: []string{"start-webserver"}, Entrypoint: []string{"/entry"},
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
	}{
		{"image", false, "image", "nginx:latest", pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_MAPPED, "app.image"},
		{"port", false, "ports", "8080 -> 80/tcp", pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_MAPPED, "app.ports"},
		{"bind", false, "volumes", "/tmp/config:/etc/nginx",
			pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_KEPT_NOT_DECLARABLE, ""},
		{"volume", false, "volumes", "data:/data", pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_MAPPED, "app.volumes"},
		{"network", false, "networks", "frontend", pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_KEPT_NOT_DECLARABLE, ""},
		{"sidecar", false, "sidecars", "sidecar", pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_KEPT_NOT_DECLARABLE, ""},
		{"compose", false, "lifecycle", "Compose orchestration is not managed by onboarding",
			pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_UNSUPPORTED, ""},
		{"cluster command", true, "command", "start-webserver",
			pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_UNSUPPORTED, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			blocks := onboardPreviewBlocks(info, sidecars, tt.stateful)
			for _, block := range blocks {
				if block.GetKind() == tt.kind && block.GetSummary() == tt.summary {
					require.Equal(t, tt.status, block.GetStatus())
					require.Equal(t, tt.path, block.GetFieldPath())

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
		Config: &container.Config{Image: "nginx", Healthcheck: &container.HealthConfig{
			Test: []string{"CMD-SHELL", "curl localhost"}, Interval: time.Second * 5,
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
