package parser

import (
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"go.vervstack.ru/Velez/internal/api/server/velez_api"
)

func FromVolume(settings *velez_api.Container_Settings) []mount.Mount {
	if settings == nil {
		return nil
	}

	if len(settings.GetVolumes()) == 0 {
		return nil
	}

	out := make([]mount.Mount, 0, len(settings.GetVolumes()))

	for _, item := range settings.GetVolumes() {
		out = append(out, volumeMount(item))
	}

	return out
}

func volumeMount(item *velez_api.Volume) mount.Mount {
	out := mount.Mount{
		Type:     mount.TypeVolume,
		Source:   item.GetVolumeName(),
		Target:   item.GetContainerPath(),
		ReadOnly: item.GetIsReadOnly(),
	}

	if item.GetSubpath() != "" {
		out.VolumeOptions = &mount.VolumeOptions{Subpath: item.GetSubpath(), NoCopy: true}
	}

	return out
}

// ToVolumesFromInspect pairs resolved volume names with the original mount
// options. Docker omits volume subpaths from the resolved MountPoint.
func ToVolumesFromInspect(info container.InspectResponse) []*velez_api.Volume {
	volumes := ToVolume(info.Mounts)
	if info.HostConfig == nil {
		return volumes
	}

	for _, source := range info.HostConfig.Mounts {
		if source.Type != mount.TypeVolume || source.VolumeOptions == nil ||
			source.VolumeOptions.Subpath == "" {
			continue
		}

		for _, item := range volumes {
			if item.GetContainerPath() == source.Target {
				subpath := source.VolumeOptions.Subpath

				item.Subpath = &subpath

				break
			}
		}
	}

	return volumes
}

// ToVolume reads the daemon's resolved mounts rather than HostConfig.Mounts,
// which stays empty for containers created with binds (`docker run -v`).
// Only volume-type mounts are representable; bind mounts are skipped.
func ToVolume(mounts []container.MountPoint) []*velez_api.Volume {
	out := make([]*velez_api.Volume, 0, len(mounts))

	for _, item := range mounts {
		if item.Type != mount.TypeVolume {
			continue
		}

		volume := &velez_api.Volume{
			VolumeName:    item.Name,
			ContainerPath: item.Destination,
			IsReadOnly:    !item.RW,
		}

		out = append(out, volume)
	}

	if len(out) == 0 {
		return nil
	}

	return out
}
