package builtin_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/domain/labels"
	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon/builtin"
)

const (
	testObsBoxSmall = "small"
)

type obsTestBoxes struct{}

func (obsTestBoxes) GetBox(_ context.Context, name string) (verv.Box, error) {
	box := verv.Box{Name: name, Cpu: 1, RamMb: 1024}

	return box, nil
}

func (obsTestBoxes) ListBoxes(_ context.Context) ([]verv.Box, error) {
	boxes := []verv.Box{{Name: testObsBoxSmall, Cpu: 1, RamMb: 1024}}

	return boxes, nil
}

func TestObservabilityBuiltinDescriptorsResolve(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		wantImage string
		wantPorts []int
		wantVol   string
		wantPath  string
	}{
		{
			name: "grafana", wantImage: "grafana/grafana:12.3",
			wantPorts: []int{3000}, wantVol: "grafana-data", wantPath: "/var/lib/grafana",
		},
		{
			name: "loki", wantImage: "grafana/loki:3.4.2",
			wantPorts: []int{3100}, wantVol: "loki-data", wantPath: "/loki",
		},
		{
			name:      "victoriametrics",
			wantImage: "victoriametrics/victoria-metrics:v1.115.0",
			wantPorts: []int{8428},
			wantVol:   "victoriametrics-data",
			wantPath:  "/storage",
		},
		{
			name:      "tempo",
			wantImage: "grafana/tempo:2.7.2",
			wantPorts: []int{3200, 4317, 4318},
			wantVol:   "tempo-data",
			wantPath:  "/var/tempo",
		},
		{
			name: "alloy", wantImage: "grafana/alloy:v1.9.1",
			wantPorts: []int{12345}, wantVol: "alloy-data", wantPath: "/var/lib/alloy",
		},
	}

	ctx := t.Context()
	resolver := vervonomicon.NewBoxResolver(obsTestBoxes{})

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			files, err := builtin.Read(tc.name)
			require.NoError(t, err)
			require.Contains(t, files, "vervonomicon.yaml")
			require.Contains(t, files, "deployment.yaml")
			require.NotContains(t, string(files["deployment.yaml"]), "password")
			require.NotContains(t, string(files["deployment.yaml"]), "latest")

			descriptor, err := vervonomicon.MergeEnvironment(files, "PROD")
			require.NoError(t, err)
			require.Equal(t, tc.name, descriptor.Index.Service.Name)
			require.Equal(t, testObsBoxSmall, descriptor.Index.Box)
			require.Contains(t, descriptor.Index.Service.Tags, "builtin")
			require.Equal(t, tc.wantImage, descriptor.Deployment.App.Image)
			require.Equal(t, testObsBoxSmall, descriptor.Deployment.App.Box)

			gotPorts := make([]int, 0, len(descriptor.Deployment.App.Ports))
			for _, p := range descriptor.Deployment.App.Ports {
				gotPorts = append(gotPorts, p.Port)
				require.Equal(t, verv.ProtocolTcp, p.Protocol)
				require.Zero(t, p.ExposeTo, "builtin descriptors must not pin host ports")
			}

			require.Equal(t, tc.wantPorts, gotPorts)
			require.Len(t, descriptor.Deployment.App.Volumes, 1)
			require.Equal(t, tc.wantVol, descriptor.Deployment.App.Volumes[0].Name)
			require.Equal(t, tc.wantPath, descriptor.Deployment.App.Volumes[0].Path)

			hc := descriptor.Deployment.App.Healthcheck
			require.NotEmpty(t, strings.TrimSpace(hc.Command+strings.Join(hc.Exec, "")))

			req, err := resolver.ResolveRequest(ctx, descriptor, "PROD", "")
			require.NoError(t, err)
			require.Equal(t, tc.wantImage, req.GetImageName())
			require.Equal(t, "PROD", req.GetEnvironment())
			require.False(t, req.GetUseImagePorts())
			require.NotEmpty(t, req.GetLabels()[labels.TagLabelPrefix+"builtin"])
		})
	}
}

func TestObservabilityBuiltinDescriptorSpecifics(t *testing.T) {
	t.Parallel()

	lokiFiles, err := builtin.Read("loki")
	require.NoError(t, err)

	lokiDesc, err := vervonomicon.MergeEnvironment(lokiFiles, "")
	require.NoError(t, err)
	require.Equal(t, "-config.file=/etc/loki/local-config.yaml", lokiDesc.Deployment.App.Command)

	tempoFiles, err := builtin.Read("tempo")
	require.NoError(t, err)

	tempoDesc, err := vervonomicon.MergeEnvironment(tempoFiles, "")
	require.NoError(t, err)
	require.Equal(t, "-config.file=/etc/tempo.yaml", tempoDesc.Deployment.App.Command)

	alloyFiles, err := builtin.Read("alloy")
	require.NoError(t, err)

	alloyDesc, err := vervonomicon.MergeEnvironment(alloyFiles, "")
	require.NoError(t, err)
	require.Contains(t, alloyDesc.Deployment.App.Command, "/etc/alloy/config.alloy")
	require.Contains(t, alloyDesc.Deployment.App.Command, "--storage.path=/var/lib/alloy")
	require.Contains(t, alloyDesc.Deployment.App.Command, "--server.http.listen-addr=0.0.0.0:12345")
	require.Equal(t, "true", alloyDesc.Deployment.App.Labels["velez.observability.alloy"])
}
