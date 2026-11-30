package dockerutils

import (
	"context"
	"io"

	"github.com/distribution/reference"
	"github.com/docker/docker/api/types/filters"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/client"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
)

// PullImage ensures name is present locally and returns its tags. An
// untagged name resolves to :latest (docker's own rule everywhere else), so
// the presence filter and the pull both use the fully qualified reference:
// docker's "reference" list filter matches any tag of a bare repo name, which
// would skip the pull whenever any other tag of the same repo is present.
func PullImage(
	ctx context.Context,
	docker client.APIClient,
	name string,
	force bool,
) (_ *velez_api.Image, err error) {
	named, err := reference.ParseNormalizedNamed(name)
	if err != nil {
		return nil, rerrors.Wrap(err, "error parsing image reference")
	}

	name = reference.FamiliarString(reference.TagNameOnly(named))

	var imageList []image.Summary

	dockerReq := image.ListOptions{
		Filters: filters.NewArgs(),
	}
	dockerReq.Filters.Add("reference", name)

	if !force {
		imageList, err = docker.ImageList(ctx, dockerReq)
		if err != nil {
			return nil, rerrors.Wrap(err, "error listing images after pulling")
		}
	}

	if len(imageList) == 0 {
		var rdr io.ReadCloser

		rdr, err = docker.ImagePull(ctx, name, image.PullOptions{})
		if err != nil {
			return nil, rerrors.Wrap(err, "error pulling image")
		}

		_, err = io.ReadAll(rdr)
		if err != nil {
			return nil, rerrors.Wrap(err, "error reading pull log")
		}

		err = rdr.Close()
		if err != nil {
			return nil, rerrors.Wrap(err, "error closing image pull reader")
		}

		imageList, err = docker.ImageList(ctx, dockerReq)
		if err != nil {
			return nil, rerrors.Wrap(err, "error listing images after pulling")
		}
	}

	if len(imageList) == 0 {
		return nil, rerrors.New("image list is empty")
	}

	if len(imageList[0].RepoTags) == 0 {
		return nil, rerrors.New("image has no tags")
	}

	return &velez_api.Image{
		Name:   imageList[0].RepoTags[0],
		Tags:   imageList[0].RepoTags,
		Labels: imageList[0].Labels,
	}, nil
}
