package container_manager

import (
	"context"

	"github.com/docker/docker/api/types/container"
	"go.redsock.ru/rerrors"

	pb "go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain/register_preview"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon"
	"go.vervstack.ru/Velez/internal/storage/environments"
)

var errOnboardStorageUnavailable = rerrors.New("vervonomicon storage is unavailable")

func (c *ContainerServiceImpl) addVervonomiconPreview(
	ctx context.Context, response *pb.PreviewRegisterContainer_Response, req *pb.RegisterContainer_Request,
	members []container.InspectResponse, serviceId, networkId string,
) error {
	if c.vervonomicons == nil {
		return rerrors.Wrap(errOnboardStorageUnavailable)
	}

	var service, network container.InspectResponse

	for _, member := range members {
		if member.ID == serviceId {
			service = member
		}

		if member.ID == networkId {
			network = member
		}
	}

	files, err := c.vervonomicons.Vervonomicons().Get(ctx, req.GetServiceName())
	if err != nil {
		return rerrors.Wrap(err)
	}

	baseFiles := files

	opts := vervonomicon.OnboardOptions{
		ServiceName: req.GetServiceName(), Environment: req.GetEnvironment(), ImageTag: req.GetImageTag(),
		ImageName:      req.GetImageName(),
		IsKeepingPorts: req.GetKeepPortMapping(), IsCluster: c.vervonomicons.IsStatefull(),
		Ports: req.GetPorts(), BindMountLinks: req.GetBindMountLinks(),
	}
	if opts.Environment == "" {
		opts.Environment = environments.DefaultEnvironmentName
	}

	if (req.GetRootContainerId() != "" || req.GetServiceContainerId() != "") && !req.GetReplaceRootPorts() {
		opts.IsKeepingPorts = true
	}

	files, err = vervonomicon.OnboardFiles(files, service, network, opts)
	if err != nil {
		return rerrors.Wrap(err)
	}

	descriptor, err := vervonomicon.MergeEnvironment(files, opts.Environment)
	if err != nil {
		return rerrors.Wrap(err)
	}

	var sensitive []string

	if descriptor.Deployment.Env != nil {
		for name := range *descriptor.Deployment.Env {
			if register_preview.IsSecretName(name) {
				sensitive = append(sensitive, name)
			}
		}
	}

	for name := range descriptor.Deployment.App.Env {
		if register_preview.IsSecretName(name) {
			sensitive = append(sensitive, name)
		}
	}

	yaml, err := vervonomicon.MarshalResolvedYaml(descriptor)
	if err != nil {
		return rerrors.Wrap(err)
	}

	yaml, err = vervonomicon.RedactResolvedYaml(yaml, sensitive)
	if err != nil {
		return rerrors.Wrap(err)
	}

	response.TargetYaml = string(yaml)
	response.Blocks = vervonomicon.OnboardDiffBlocks(service, network, opts, descriptor)

	request, err := vervonomicon.OnboardRequestBytes(req)
	if err != nil {
		return rerrors.Wrap(err)
	}

	snapshot := vervonomicon.OnboardSnapshot{
		Base: baseFiles, Target: files, Request: request, Blocks: response.GetBlocks(),
	}

	response.PreviewToken, err = vervonomicon.SealOnboardSnapshot(snapshot)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}
