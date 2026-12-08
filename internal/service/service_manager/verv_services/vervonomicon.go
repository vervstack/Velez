package verv_services

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/docker/docker/api/types/container"
	"go.redsock.ru/evon"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

// GetVervonomicon resolves the .verv/ descriptor a service currently
// deploys from, per docs/features/vervonomicon.md. Absence of a descriptor
// (or of a running instance to read one from) is reported as
// VervonomiconResult.NoDescriptor, never an error - the transport layer
// turns that into a clean empty response.
func (v *VervServicesServiceImpl) GetVervonomicon(
	ctx context.Context, req domain.GetVervonomiconReq,
) (domain.VervonomiconResult, error) {
	files, err := v.dataStorage.Vervonomicons().Get(ctx, req.ServiceName)
	if err != nil {
		return domain.VervonomiconResult{}, rerrors.Wrap(err, "error reading stored vervonomicon")
	}

	var descriptor verv.Descriptor

	if files != nil {
		descriptor, err = vervonomicon.MergeEnvironment(files, req.Environment)
	} else {
		var image string

		image, err = v.currentServiceImage(ctx, req.ServiceName, req.Environment)
		if err != nil {
			return domain.VervonomiconResult{}, rerrors.Wrap(err)
		}

		if image == "" {
			return domain.VervonomiconResult{NoDescriptor: true}, nil
		}

		descriptor, files, err = v.readVervonomicon(ctx, req.ServiceName, image, req.Environment)
	}

	if err != nil {
		if errors.Is(err, user_errors.ErrVervonomiconDescriptorNotFound) {
			return domain.VervonomiconResult{NoDescriptor: true}, nil
		}

		return domain.VervonomiconResult{}, rerrors.Wrap(err)
	}

	resolvedYaml, err := vervonomicon.MarshalResolvedYaml(descriptor)
	if err != nil {
		return domain.VervonomiconResult{}, rerrors.Wrap(err, "error marshalling resolved vervonomicon")
	}

	resourceStatuses, err := v.reconcileResources(ctx, req.ServiceName, descriptor.Resources)
	if err != nil {
		return domain.VervonomiconResult{}, rerrors.Wrap(err, "error reconciling vervonomicon resources")
	}

	result := domain.VervonomiconResult{
		Raw:              files,
		ResolvedYaml:     string(resolvedYaml),
		Source:           descriptor.Source,
		Environment:      req.Environment,
		ResourceStatuses: resourceStatuses,
	}

	return result, nil
}

func (v *VervServicesServiceImpl) currentServiceImage(
	ctx context.Context, serviceName, environment string,
) (string, error) {
	if serviceName == "" {
		return "", nil
	}

	candidate, err := v.primaryServiceContainer(ctx, serviceName, environment, false)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	if candidate == nil {
		return "", nil
	}

	return candidate.Image, nil
}

func (v *VervServicesServiceImpl) primaryServiceContainer(
	ctx context.Context, serviceName, environment string, isRunningRequired bool,
) (*container.Summary, error) {
	runtime, err := v.runtimes.Runtime(ctx, environment)
	if err != nil {
		return nil, rerrors.Wrap(err, "error resolving environment")
	}

	request := &velez_api.ListSmerds_Request{}

	containers, err := runtime.ListContainers(ctx, request)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing service containers")
	}

	return selectPrimaryServiceContainer(serviceName, containers, isRunningRequired)
}

func selectPrimaryServiceContainer(
	serviceName string, containers []container.Summary, isRunningRequired bool,
) (*container.Summary, error) {
	selected, err := vervonomicon.SelectPrimaryServiceContainer(serviceName, containers, isRunningRequired)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return selected, nil
}

// readVervonomicon reads .verv/ out of image and merges the <environment>/
// overlay. user_errors.ErrVervonomiconDescriptorNotFound propagates unwrapped
// so callers can tell it apart from a descriptor that exists but is
// malformed, via errors.Is.
func (v *VervServicesServiceImpl) readVervonomicon(
	ctx context.Context, serviceName, image, environment string,
) (verv.Descriptor, map[string][]byte, error) {
	files, err := v.vervSource.Read(ctx, serviceName, image)
	if err != nil {
		return verv.Descriptor{}, nil, rerrors.Wrap(err, "error reading vervonomicon from image")
	}

	descriptor, err := vervonomicon.MergeEnvironment(files, environment)
	if err != nil {
		return verv.Descriptor{}, nil, rerrors.Wrap(err, "error merging vervonomicon environment overlay")
	}

	descriptor.Source = verv.SourceKindImage

	return descriptor, files, nil
}

func (v *VervServicesServiceImpl) BuildVervonomicon(
	ctx context.Context, req domain.GetVervonomiconReq,
) (domain.VervonomiconResult, error) {
	if req.ServiceName == "" {
		return domain.VervonomiconResult{}, rerrors.New("service name is required")
	}

	candidate, err := v.primaryServiceContainer(ctx, req.ServiceName, req.Environment, true)
	if err != nil {
		return domain.VervonomiconResult{}, rerrors.Wrap(err)
	}

	if candidate == nil {
		return domain.VervonomiconResult{}, rerrors.New("service %q has no running container", req.ServiceName)
	}

	containerId := candidate.ID

	runtime, err := v.runtimes.Runtime(ctx, req.Environment)
	if err != nil {
		return domain.VervonomiconResult{}, rerrors.Wrap(err, "error resolving environment")
	}

	info, found, err := runtime.Inspect(ctx, containerId)
	if err != nil {
		return domain.VervonomiconResult{}, rerrors.Wrap(err, "error inspecting service container")
	}

	if !found || info.Config == nil {
		return domain.VervonomiconResult{}, rerrors.New("container %q not found", containerId)
	}

	configName := vervonomicon.MatreshkaConfigName(req.ServiceName, info.Config.Image, info.Config.Labels)
	meta := domain.ConfigMeta{Name: configName}

	root, err := v.configService.GetEnvFromApi(ctx, meta)
	if err != nil {
		return domain.VervonomiconResult{}, rerrors.Wrap(err, "error reading matreshka variables")
	}

	variables := make(map[string]string)

	if root != nil {
		nodes := evon.NodeStorage{}
		nodes.AddNode(root)

		for _, node := range nodes {
			if node.Value != nil {
				variables[node.Name] = fmt.Sprint(node.Value)
			}
		}
	}

	files, err := vervonomicon.BuildFromInspect(req.ServiceName, info, variables)
	if err != nil {
		return domain.VervonomiconResult{}, rerrors.Wrap(err, "error generating vervonomicon")
	}

	files, err = v.captureClusterDependencies(ctx, req.ServiceName, files)
	if err != nil {
		return domain.VervonomiconResult{}, rerrors.Wrap(err)
	}

	all, err := runtime.ListAllContainers(ctx, 0)
	if err != nil {
		return domain.VervonomiconResult{}, rerrors.Wrap(err, "error listing network group")
	}

	host, members, err := vervonomicon.NetworkGroup(all, containerId)
	if err != nil {
		return domain.VervonomiconResult{}, rerrors.Wrap(err, "error discovering network group")
	}

	inspected := make([]container.InspectResponse, 0, len(members))
	for _, member := range members {
		memberInfo, isFound, inspectErr := runtime.InspectAny(ctx, member.ID)
		if inspectErr != nil {
			return domain.VervonomiconResult{}, rerrors.Wrap(inspectErr, "error inspecting network group member")
		}

		if !isFound {
			return domain.VervonomiconResult{}, rerrors.New("network group member %q disappeared", member.ID)
		}

		inspected = append(inspected, memberInfo)
	}

	files, err = vervonomicon.WithSidecarGroup(files, strings.TrimPrefix(host.Names[0], "/"), inspected, variables)
	if err != nil {
		return domain.VervonomiconResult{}, rerrors.Wrap(err, "error generating sidecars")
	}

	err = v.dataStorage.Vervonomicons().Put(ctx, req.ServiceName, files)
	if err != nil {
		return domain.VervonomiconResult{}, rerrors.Wrap(err, "error storing vervonomicon")
	}

	return v.GetVervonomicon(ctx, req)
}

func (v *VervServicesServiceImpl) captureClusterDependencies(
	ctx context.Context, serviceName string, files map[string][]byte,
) (map[string][]byte, error) {
	if !v.dataStorage.IsStatefull() {
		return files, nil
	}

	dependencies, err := v.dataStorage.ServiceDependencies().GetDependencies(ctx, serviceName)
	if err != nil {
		return nil, rerrors.Wrap(err, "error reading service dependencies")
	}

	names := make([]string, 0, len(dependencies))
	for _, dependency := range dependencies {
		names = append(names, dependency.TargetService)
	}

	files, err = vervonomicon.WithDependencies(files, "", names)
	if err != nil {
		return nil, rerrors.Wrap(err, "error generating service dependencies")
	}

	return files, nil
}
