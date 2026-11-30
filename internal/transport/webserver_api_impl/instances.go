package webserver_api_impl

import (
	"context"

	"go.redsock.ru/rerrors"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/transport/common"
)

func (impl *Impl) CreateWebServer(
	ctx context.Context, req *pb.CreateWebServer_Request,
) (*pb.CreateWebServer_Response, error) {
	err := impl.webServerService.CreateInstance(ctx, req)
	if err != nil {
		return nil, rerrors.Wrap(err, "error creating WebServer")
	}

	resp := &pb.CreateWebServer_Response{EntityId: req.GetName(), Action: jobs.CreateWebServerAction}

	return resp, nil
}

func (impl *Impl) ListWebServers(
	ctx context.Context, req *pb.ListWebServers_Request,
) (*pb.ListWebServers_Response, error) {
	paging := common.FromPaging(req.GetPaging())

	instances, total, err := impl.webServerService.ListInstances(ctx, paging)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing WebServers")
	}

	tasks, err := impl.provisioning.List(ctx, jobs.CreateWebServerAction, jobs.DropWebServerAction)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing WebServer provisioning tasks")
	}

	out := make([]*pb.WebServer, 0, len(instances))
	for _, instance := range instances {
		out = append(out, toPbWebServer(instance))
	}

	resp := &pb.ListWebServers_Response{
		Instances:    out,
		Total:        total,
		Provisioning: common.ProvisioningTasksToPb(tasks),
	}

	return resp, nil
}

func (impl *Impl) GetWebServer(
	ctx context.Context, req *pb.GetWebServer_Request,
) (*pb.GetWebServer_Response, error) {
	instance, err := impl.webServerService.GetInstance(ctx, req.GetName())
	if err != nil {
		return nil, rerrors.Wrap(err, "error getting WebServer")
	}

	resp := &pb.GetWebServer_Response{Instance: toPbWebServer(instance)}

	return resp, nil
}

func (impl *Impl) DropWebServer(
	ctx context.Context, req *pb.DropWebServer_Request,
) (*pb.DropWebServer_Response, error) {
	err := impl.webServerService.DropInstance(ctx, req.GetName())
	if err != nil {
		return nil, rerrors.Wrap(err, "error dropping WebServer")
	}

	resp := &pb.DropWebServer_Response{EntityId: req.GetName(), Action: jobs.DropWebServerAction}

	return resp, nil
}

func toPbWebServer(instance domain.WebServer) *pb.WebServer {
	return &pb.WebServer{
		Name:        instance.Name,
		Image:       instance.Image,
		HttpPort:    instance.HTTPPort,
		HttpsPort:   instance.HTTPSPort,
		Status:      instance.Status,
		CreatedAt:   timestamppb.New(instance.CreatedAt),
		Environment: instance.Environment,
	}
}
