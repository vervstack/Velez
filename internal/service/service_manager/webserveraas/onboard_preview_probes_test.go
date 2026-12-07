package webserveraas

import (
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/stretchr/testify/require"

	pb "go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain/probes"
)

func TestPreviewProbeOverrides(t *testing.T) {
	t.Parallel()

	target := &pb.Probe_TcpTarget{Port: 80}
	probe := &pb.Probe{Type: pb.Probe_TCP, IntervalSecond: 5, Target: &pb.Probe_TcpTarget_{TcpTarget: target}}
	req := &pb.GetOnboardPreview_Request{LivenessProbe: probe}
	existing := &pb.OnboardPreviewBlock{
		Kind: previewProbeKind, Title: previewLivenessPath, Summary: "previous",
		Status: pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_UNSUPPORTED,
	}
	initial := []*pb.OnboardPreviewBlock{existing}
	blocks, err := previewProbeOverrides(initial, req)
	require.NoError(t, err)
	require.Len(t, blocks, 1)
	require.Equal(t, "previous", blocks[0].GetSummary())
	require.Contains(t, blocks[0].GetTargetSummary(), "80")
	require.Equal(t, previewLivenessPath, blocks[0].GetFieldPath())
	require.Equal(t, pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_MAPPED, blocks[0].GetStatus())
}

func TestPreviewProbeOverridesStatefulLabels(t *testing.T) {
	t.Parallel()

	info := container.InspectResponse{
		ContainerJSONBase: &container.ContainerJSONBase{HostConfig: &container.HostConfig{}},
		Config:            &container.Config{Labels: map[string]string{probes.LivenessLabel: "old"}},
	}
	target := &pb.Probe_TcpTarget{Port: 80}
	probe := &pb.Probe{Type: pb.Probe_TCP, IntervalSecond: 5, Target: &pb.Probe_TcpTarget_{TcpTarget: target}}
	req := &pb.GetOnboardPreview_Request{LivenessProbe: probe}
	blocks, err := previewProbeOverrides(onboardPreviewBlocks(info, nil, true), req)
	require.NoError(t, err)

	for _, block := range blocks {
		if block.GetKind() == previewProbeKind {
			require.Equal(t, "old", block.GetSummary())
			require.Contains(t, block.GetTargetSummary(), "80")

			return
		}
	}

	t.Fatal("probe block missing")
}
