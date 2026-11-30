package webserver_api_impl

import (
	"context"

	"go.redsock.ru/rerrors"

	pb "go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
)

func (impl *Impl) ListWebServerConfigs(
	ctx context.Context, req *pb.ListWebServerConfigs_Request,
) (*pb.ListWebServerConfigs_Response, error) {
	files, err := impl.webServerService.ListConfigs(ctx, req.GetName())
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing WebServer configs")
	}

	out := make([]*pb.WebServerConfigFile, 0, len(files))
	for _, file := range files {
		out = append(out, toPbWebServerConfigFile(file))
	}

	return &pb.ListWebServerConfigs_Response{Files: out}, nil
}

func (impl *Impl) GetWebServerConfig(
	ctx context.Context, req *pb.GetWebServerConfig_Request,
) (*pb.GetWebServerConfig_Response, error) {
	content, err := impl.webServerService.GetConfig(ctx, req.GetName(), req.GetFileName())
	if err != nil {
		return nil, rerrors.Wrap(err, "error getting WebServer config")
	}

	return &pb.GetWebServerConfig_Response{Content: content}, nil
}

func (impl *Impl) PutWebServerConfig(
	ctx context.Context, req *pb.PutWebServerConfig_Request,
) (*pb.PutWebServerConfig_Response, error) {
	validatorOutput, err := impl.webServerService.PutConfig(
		ctx, req.GetName(), req.GetFileName(), req.GetContent(), req.GetSaveMode())
	if err != nil {
		return nil, rerrors.Wrap(err, "error saving WebServer config")
	}

	isSaved := req.GetSaveMode() == pb.WebServerConfigSaveMode_WEB_SERVER_CONFIG_SAVE_MODE_APPLY

	return &pb.PutWebServerConfig_Response{IsSaved: isSaved, ValidatorOutput: validatorOutput}, nil
}

func (impl *Impl) CreateWebServerSite(
	ctx context.Context, req *pb.CreateWebServerSite_Request,
) (*pb.CreateWebServerSite_Response, error) {
	err := impl.webServerService.CreateSite(ctx, req.GetName(), req.GetFileName(), req.GetContent())
	if err != nil {
		return nil, rerrors.Wrap(err, "error creating WebServer site")
	}

	return &pb.CreateWebServerSite_Response{IsCreated: true}, nil
}

func (impl *Impl) SetWebServerSiteEnabled(
	ctx context.Context, req *pb.SetWebServerSiteEnabled_Request,
) (*pb.SetWebServerSiteEnabled_Response, error) {
	err := impl.webServerService.SetSiteEnabled(ctx, req.GetName(), req.GetFileName(), req.GetIsEnabled())
	if err != nil {
		return nil, rerrors.Wrap(err, "error toggling WebServer site")
	}

	return &pb.SetWebServerSiteEnabled_Response{IsEnabled: req.GetIsEnabled()}, nil
}

func toPbWebServerConfigFile(file domain.WebServerConfigEntry) *pb.WebServerConfigFile {
	return &pb.WebServerConfigFile{
		FileName:  file.FileName,
		IsEnabled: file.IsEnabled,
		IsBase:    file.IsBase,
	}
}
