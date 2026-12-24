package settings_api_impl

import (
	"context"

	"go.redsock.ru/rerrors"

	pb "go.vervstack.ru/Velez/internal/api/server/velez_api"
)

func (impl *Impl) GetDaemonConfig(
	ctx context.Context,
	_ *pb.GetDaemonConfig_Request,
) (*pb.GetDaemonConfig_Response, error) {
	cfg, err := impl.settingsService.GetDaemonConfig(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err, "error getting daemon.json")
	}

	resp := &pb.GetDaemonConfig_Response{
		IsMounted: cfg.IsMounted,
		Content:   cfg.Content,
	}

	return resp, nil
}

func (impl *Impl) SetupDaemonConfig(
	ctx context.Context,
	_ *pb.SetupDaemonConfig_Request,
) (*pb.SetupDaemonConfig_Response, error) {
	err := impl.settingsService.SetupDaemonConfig(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err, "error setting up daemon.json mount")
	}

	resp := &pb.SetupDaemonConfig_Response{}

	return resp, nil
}

func (impl *Impl) SaveDaemonConfig(
	ctx context.Context,
	req *pb.SaveDaemonConfig_Request,
) (*pb.SaveDaemonConfig_Response, error) {
	saved, err := impl.settingsService.SaveDaemonConfig(ctx, req.GetContent())
	if err != nil {
		return nil, rerrors.Wrap(err, "error saving daemon.json")
	}

	resp := &pb.SaveDaemonConfig_Response{Content: saved}

	return resp, nil
}
