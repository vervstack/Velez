package webserveraas

import (
	"go.redsock.ru/rerrors"
	"google.golang.org/protobuf/encoding/protojson"

	pb "go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain/probes"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

const (
	previewLivenessPath  = "app.liveness_probe"
	previewReadinessPath = "app.readiness_probe"
	previewProbeKind     = "probes"
)

func previewProbeOverrides(
	blocks []*pb.OnboardPreviewBlock, req *pb.GetOnboardPreview_Request,
) ([]*pb.OnboardPreviewBlock, error) {
	for _, item := range []struct {
		probe *pb.Probe
		path  string
	}{
		{req.GetLivenessProbe(), previewLivenessPath},
		{req.GetReadinessProbe(), previewReadinessPath},
	} {
		if item.probe == nil {
			continue
		}

		err := probes.Validate(item.probe)
		if err != nil {
			return nil, rerrors.Wrap(user_errors.New(err.Error()))
		}

		value, err := protojson.Marshal(item.probe)
		if err != nil {
			return nil, rerrors.Wrap(err)
		}

		found := false

		for _, block := range blocks {
			if block.GetKind() != previewProbeKind || block.GetTitle() != item.path {
				continue
			}

			block.Status = pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_MAPPED
			block.FieldPath = item.path
			block.TargetSummary = string(value)
			found = true
		}

		if !found {
			block := &pb.OnboardPreviewBlock{
				Kind: previewProbeKind, Title: item.path, Summary: "Not configured",
				Status:    pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_MAPPED,
				FieldPath: item.path, TargetSummary: string(value),
			}

			blocks = append(blocks, block)
		}
	}

	return blocks, nil
}
