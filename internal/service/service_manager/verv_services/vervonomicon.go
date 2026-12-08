package verv_services

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/docker/docker/api/types/container"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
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
	var (
		selected    *container.Summary
		isAmbiguous bool
	)

	for i := range containers {
		candidate := &containers[i]
		if candidate.Labels[labels.CreatedWithVelezLabel] != strconv.FormatBool(true) ||
			labels.ServiceName(candidate.Labels, candidate.Names) != serviceName ||
			candidate.Labels[labels.Sidecar] == strconv.FormatBool(true) ||
			(isRunningRequired && candidate.State != container.StateRunning) {
			continue
		}

		if len(candidate.Names) > 0 && strings.TrimPrefix(candidate.Names[0], "/") == serviceName {
			return candidate, nil
		}

		if selected != nil {
			isAmbiguous = true
		}

		selected = candidate
	}

	if isAmbiguous {
		return nil, rerrors.New("service %q has multiple containers without a matching primary", serviceName)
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

	if !found {
		return domain.VervonomiconResult{}, rerrors.New("container %q not found", containerId)
	}

	files, err := vervonomicon.BuildFromInspect(req.ServiceName, info)
	if err != nil {
		return domain.VervonomiconResult{}, rerrors.Wrap(err, "error generating vervonomicon")
	}

	err = v.dataStorage.Vervonomicons().Put(ctx, req.ServiceName, files)
	if err != nil {
		return domain.VervonomiconResult{}, rerrors.Wrap(err, "error storing vervonomicon")
	}

	return v.GetVervonomicon(ctx, req)
}
