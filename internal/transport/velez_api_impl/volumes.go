package velez_api_impl

import (
	"context"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/volume"
	"go.redsock.ru/rerrors"
	"golang.org/x/sync/singleflight"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
)

var volumeUsageGroup singleflight.Group

func (impl *Impl) ListVolumes(
	ctx context.Context,
	req *velez_api.ListVolumes_Request,
) (*velez_api.ListVolumes_Response, error) {
	listOpts := volume.ListOptions{}

	listed, err := impl.dockerAPI.VolumeList(ctx, listOpts)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing docker volumes")
	}

	resp := &velez_api.ListVolumes_Response{
		Volumes: make([]*velez_api.VolumeInfo, 0, len(listed.Volumes)),
	}

	for _, v := range listed.Volumes {
		if v == nil {
			continue
		}

		item := &velez_api.VolumeInfo{Name: v.Name}

		resp.Volumes = append(resp.Volumes, item)
	}

	if !req.GetIncludeUsage() {
		return resp, nil
	}

	res, err, _ := volumeUsageGroup.Do("docker-volume-disk-usage", func() (any, error) {
		usageOpts := types.DiskUsageOptions{
			Types: []types.DiskUsageObject{types.VolumeObject},
		}

		usage, usageErr := impl.dockerAPI.DiskUsage(ctx, usageOpts)
		if usageErr != nil {
			return nil, rerrors.Wrap(usageErr, "error calling docker DiskUsage")
		}

		return &usage, nil
	})
	if err != nil {
		return nil, rerrors.Wrap(err, "error querying docker volume disk usage")
	}

	usage, ok := res.(*types.DiskUsage)
	if !ok {
		return nil, rerrors.New("unexpected type of shared docker disk usage result")
	}

	sizes := make(map[string]int64, len(usage.Volumes))

	var total int64

	for _, uv := range usage.Volumes {
		if uv == nil {
			continue
		}

		var size int64

		if uv.UsageData != nil && uv.UsageData.Size > 0 {
			size = uv.UsageData.Size
		}

		sizes[uv.Name] = size

		total += size
	}

	for _, item := range resp.GetVolumes() {
		if size, ok := sizes[item.GetName()]; ok {
			sizeCopy := size

			item.SizeBytes = &sizeCopy
		}
	}

	resp.TotalSizeBytes = &total

	return resp, nil
}
