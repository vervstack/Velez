package container_manager

import (
	"context"
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
)

func Test_OnboardingServiceType(t *testing.T) {
	t.Parallel()

	const (
		pgImage     = "postgres:18"
		garageImage = "dxflrs/garage:v2.4.0"
	)

	configVolume := container.MountPoint{Type: mount.TypeVolume, Destination: domain.WebServerConfigDir}
	configBind := container.MountPoint{Type: mount.TypeBind, Destination: domain.WebServerConfigDir}
	configTmpfs := container.MountPoint{Type: mount.TypeTmpfs, Destination: domain.WebServerConfigDir}

	tests := []struct {
		name      string
		container container.Summary
		isBound   bool
		want      string
	}{
		{name: "postgres image", container: container.Summary{
			Image: "mirror:5000/db/postgres:18", State: container.StateRunning,
		}, want: postgresServiceType},
		{name: "registry image", container: container.Summary{
			Image: "registry:2", State: container.StateRunning,
		}, want: registryServiceType},
		{name: "redis image", container: container.Summary{
			Image: "redis:7.4-alpine", State: container.StateRunning,
		}, want: "redis"},
		{name: "redis sentinel", container: container.Summary{
			Image: "redis:7", State: container.StateRunning,
			Labels: map[string]string{labels.RedisSentinelLabel: "cache"},
		}},
		{name: "gitlab runner", container: container.Summary{
			Image: "mirror/gitlab-runner:alpine", State: container.StateRunning,
		}, want: gitlabRunnerServiceType},
		{name: "github runner", container: container.Summary{
			Image: "ghcr.io/actions/actions-runner:latest", State: container.StateRunning,
		}, want: githubRunnerServiceType},
		{name: "headscale digest", container: container.Summary{
			Image: "mirror:5000/team/headscale@sha256:abc", State: container.StateRunning,
		}, want: "headscale"},
		{name: "garage image", container: container.Summary{
			Image: garageImage, State: container.StateRunning,
		}, want: "s3"},
		{name: "garage digest from mirror", container: container.Summary{
			Image: "mirror:5000/team/garage@sha256:abc", State: container.StateRunning,
		}, want: "s3"},
		{name: "garage web ui", container: container.Summary{
			Image: "team/garage-webui:latest", State: container.StateRunning,
		}},
		{name: "bound garage", container: container.Summary{
			Image: garageImage, State: container.StateRunning,
		}, isBound: true},
		{name: "stopped garage", container: container.Summary{
			Image: garageImage, State: container.StateExited,
		}},
		{name: "similar headscale name", container: container.Summary{
			Image: "team/headscale-tools:latest", State: container.StateRunning,
		}},
		{name: "bound headscale", container: container.Summary{
			Image: "headscale/headscale:latest", State: container.StateRunning,
		}, isBound: true},
		{name: "stopped", container: container.Summary{Image: pgImage, State: container.StateExited}},
		{name: "bound", container: container.Summary{Image: pgImage, State: container.StateRunning}, isBound: true},
		{name: "registered", container: container.Summary{
			Image: pgImage, State: container.StateRunning, Labels: map[string]string{labels.CreatedWithVelezLabel: "true"},
		}},
		{name: "linked", container: container.Summary{
			Image: pgImage, State: container.StateRunning, Labels: map[string]string{labels.VervServiceLabel: ""},
		}},
		{name: "nginx volume", container: container.Summary{
			Image: "team/my-nginx:alpine", State: container.StateRunning, Mounts: []container.MountPoint{configVolume},
		}, want: webServerServiceType},
		{name: "angie bind", container: container.Summary{
			Image: "team/angie:latest", State: container.StateRunning, Mounts: []container.MountPoint{configBind},
		}, want: webServerServiceType},
		{name: "nginx tmpfs", container: container.Summary{
			Image: "nginx:alpine", State: container.StateRunning, Mounts: []container.MountPoint{configTmpfs},
		}},
		{name: "nginx without mount", container: container.Summary{Image: "nginx:alpine", State: container.StateRunning}},
		{name: "unrecognized", container: container.Summary{Image: "postgres-tools:18", State: container.StateRunning}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := onboardingServiceType(test.container, test.isBound)
			require.Equal(t, test.want, got)
		})
	}
}

func Test_DaemonIdentity(t *testing.T) {
	t.Parallel()

	for _, endpoint := range []string{"unix:///var/run/docker.sock", "tcp://localhost:2375", "tcp://[::1]:2375"} {
		require.NotEqual(t, daemonIdentity("node-a", endpoint), daemonIdentity("node-b", endpoint))
	}

	require.Equal(t, daemonIdentity("node-a", "tcp://dockerd:2375"), daemonIdentity("node-b", "tcp://dockerd:2375"))
}

func Test_CollectOnboardingCandidates_DeduplicatesAndSkipsFailedDaemons(t *testing.T) {
	t.Parallel()

	first := OnboardingCandidate{
		Daemon: "node:local", Container: &velez_api.OnboardingCandidate{ContainerId: "id"},
	}
	duplicate := OnboardingCandidate{
		Daemon: "tcp://docker:2375", Container: &velez_api.OnboardingCandidate{ContainerId: "id"},
	}
	results := []onboardingDaemonResult{
		{candidates: []OnboardingCandidate{first}},
		{err: context.DeadlineExceeded},
		{candidates: []OnboardingCandidate{duplicate}},
	}
	want := []OnboardingCandidate{first}

	got, err := collectOnboardingCandidates(results)
	require.NoError(t, err)
	require.Equal(t, want, got)
}
