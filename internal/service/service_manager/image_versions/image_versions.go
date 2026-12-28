package image_versions

import (
	"context"
	"slices"
	"strings"

	"github.com/distribution/reference"
	"github.com/docker/docker/client"
	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/imagetags"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

type ServiceImpl struct {
	runtimes  container_runtime.RuntimeResolver
	dockerAPI client.APIClient
	tags      *imagetags.Client
}

func New(runtimes container_runtime.RuntimeResolver, dockerAPI client.APIClient) *ServiceImpl {
	return &ServiceImpl{runtimes: runtimes, dockerAPI: dockerAPI, tags: imagetags.New()}
}

func (s *ServiceImpl) ListContainerImageVersions(
	ctx context.Context,
	req *velez_api.ListContainerImageVersions_Request,
) (*velez_api.ListContainerImageVersions_Response, error) {
	resp := &velez_api.ListContainerImageVersions_Response{}

	if repoImage := strings.TrimSpace(req.GetImage()); repoImage != "" {
		tags, err := listTagsForRepository(ctx, repoImage)
		if err != nil {
			return nil, rerrors.Wrap(err, "error listing tags for image repository")
		}

		slices.Sort(tags)

		resp.Tags = tags

		return resp, nil
	}

	runtime, err := s.runtimes.Runtime(ctx, req.GetEnvironment())
	if err != nil {
		return nil, rerrors.Wrap(err, "error resolving runtime")
	}

	info, found, err := runtime.InspectAny(ctx, req.GetContainerId())
	if err != nil {
		return nil, rerrors.Wrap(err, "error inspecting container")
	}

	if !found {
		return nil, rerrors.Wrap(user_errors.ErrRegisterContainerNotFound)
	}

	img, err := s.dockerAPI.ImageInspect(ctx, info.Image)
	if err != nil {
		return nil, rerrors.Wrap(err, "error inspecting image")
	}

	var configImage string

	if info.Config != nil {
		configImage = info.Config.Image
	}

	repository, digest, isResolved := selectRepositoryAndDigest(configImage, img.RepoDigests)
	if !isResolved {
		return resp, nil
	}

	tags, err := s.tags.TagsForDigest(ctx, repository, digest)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing tags for digest")
	}

	slices.Sort(tags)

	resp.Tags = tags

	return resp, nil
}

func listTagsForRepository(ctx context.Context, imageRef string) ([]string, error) {
	named := repositoryFromConfigImage(imageRef)
	if named == nil {
		return nil, rerrors.New("invalid image repository reference: " + imageRef)
	}

	repo, err := name.NewRepository(reference.Domain(named) + "/" + reference.Path(named))
	if err != nil {
		return nil, rerrors.Wrap(err, "error parsing repository")
	}

	tags, err := remote.List(repo,
		remote.WithContext(ctx),
		remote.WithAuth(authn.Anonymous),
	)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing registry tags")
	}

	return tags, nil
}
