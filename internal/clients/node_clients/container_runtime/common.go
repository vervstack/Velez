package container_runtime

import (
	"context"
	"io"
	"maps"
	"strconv"
	"strings"

	"github.com/containerd/errdefs"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/api/types/volume"
	"github.com/docker/docker/client"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/clients/node_clients/docker"
	"go.vervstack.ru/Velez/internal/clients/node_clients/docker/dockerutils"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

// commonRuntime backs operations that don't differ by backend. It only needs a
// raw client.APIClient and doesn't know - or care - whether that connection
// points at the node's shared daemon or at one dedicated to a single
// environment.
//
// CreateNetwork/ConnectToNetwork/DisconnectFromNetworks are NOT here despite
// being backend-agnostic in principle: docs/container_runtimes/roadmap.md's
// Stage 4 design tied them to dockerRuntime instead, since a network name
// needs the same name-resolution translation container names get.
type commonRuntime struct {
	cli        client.APIClient
	addressing Addressing
}

// ContainerAddress reports the host:port Velez dials to reach containerPort
// of the inspected container.
func (c *commonRuntime) ContainerAddress(info container.InspectResponse, containerPort int) (string, error) {
	address, err := c.addressing.Address(info, containerPort)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	return address, nil
}

// PullImage mirrors docker.Docker.PullImage exactly (same dockerutils.PullImage
// call, same follow-up ImageInspect) - duplicated rather than delegated to
// avoid commonRuntime depending on the node_clients.Docker wrapper type.
func (c *commonRuntime) PullImage(ctx context.Context, imageName string) (image.InspectResponse, error) {
	pulled, err := dockerutils.PullImage(ctx, c.cli, imageName, false)
	if err != nil {
		return image.InspectResponse{}, rerrors.Wrap(err, "error pulling image")
	}

	// Inspect the reference the pull actually resolved - the raw imageName
	// may be untagged while the resolved tag (e.g. :latest) is what exists.
	img, err := c.cli.ImageInspect(ctx, pulled.GetName())
	if err != nil {
		return image.InspectResponse{}, rerrors.Wrap(err, "error inspecting image")
	}

	return img, nil
}

// ListOccupiedPorts mirrors docker.Docker.ListOccupiedPorts exactly: every
// public port bound by any container on the daemon, unfiltered by suffix - see
// this method's doc comment on the ContainerRuntime interface for why that's
// correct here specifically.
func (c *commonRuntime) ListOccupiedPorts(ctx context.Context) ([]uint32, error) {
	containerList, err := c.cli.ContainerList(ctx, container.ListOptions{})
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing containers")
	}

	usedPorts := make([]uint32, 0)

	for _, cont := range containerList {
		for _, p := range cont.Ports {
			if p.PublicPort != 0 {
				usedPorts = append(usedPorts, uint32(p.PublicPort))
			}
		}
	}

	return usedPorts, nil
}

// ListAllContainers lists every container on the daemon, unfiltered - see
// this method's doc comment on the ContainerRuntime interface for why that's
// correct here specifically.
func (c *commonRuntime) ListAllContainers(ctx context.Context, limit uint32) ([]container.Summary, error) {
	list, err := c.cli.ContainerList(ctx, container.ListOptions{All: true, Limit: int(limit)})
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing containers")
	}

	return list, nil
}

// InspectAny inspects a single container by literal Docker id, unfiltered -
// see this method's doc comment on the ContainerRuntime interface for why
// that's correct here specifically.
func (c *commonRuntime) InspectAny(ctx context.Context, id string) (container.InspectResponse, bool, error) {
	info, err := c.cli.ContainerInspect(ctx, id)
	if err != nil {
		if strings.Contains(err.Error(), docker.NoSuchContainerError) {
			return container.InspectResponse{}, false, nil
		}

		return container.InspectResponse{}, false, rerrors.Wrap(err, "error inspecting container")
	}

	return info, true, nil
}

// Logs opens the container's log stream by literal Docker id - see this
// method's doc comment on the ContainerRuntime interface.
func (c *commonRuntime) Logs(ctx context.Context, id string, req LogsRequest) (io.ReadCloser, error) {
	opts := container.LogsOptions{
		ShowStdout: true,
		ShowStderr: true,
		Timestamps: true,
		Follow:     req.IsFollow,
		Tail:       strconv.FormatUint(uint64(req.Tail), 10),
	}

	reader, err := c.cli.ContainerLogs(ctx, id, opts)
	if err != nil {
		if strings.Contains(err.Error(), docker.NoSuchContainerError) {
			return nil, rerrors.Wrap(user_errors.ErrNoSuchContainer)
		}

		return nil, rerrors.Wrap(err, "error opening container logs")
	}

	return reader, nil
}

// EnsureVolume creates the volume unless one with the same driver and options
// already exists - see this method's doc comment on the ContainerRuntime
// interface.
func (c *commonRuntime) EnsureVolume(ctx context.Context, req EnsureVolumeRequest) error {
	existing, err := c.cli.VolumeInspect(ctx, req.Name)
	if err == nil {
		return volumeMatches(existing, req)
	}

	if !errdefs.IsNotFound(err) {
		return rerrors.Wrap(err, "error inspecting volume")
	}

	createOptions := volume.CreateOptions{
		Name:       req.Name,
		Driver:     req.Driver,
		DriverOpts: req.DriverOpts,
		Labels:     req.Labels,
	}

	created, err := c.cli.VolumeCreate(ctx, createOptions)
	if err != nil {
		return rerrors.Wrap(err, "error creating volume")
	}

	return volumeMatches(created, req)
}

// RemoveVolume deletes the volume; one that is already gone counts as removed.
func (c *commonRuntime) RemoveVolume(ctx context.Context, name string) error {
	err := c.cli.VolumeRemove(ctx, name, false)
	if err != nil && !errdefs.IsNotFound(err) {
		return rerrors.Wrap(err, "error removing volume")
	}

	return nil
}

func volumeMatches(existing volume.Volume, req EnsureVolumeRequest) error {
	driver := req.Driver
	if driver == "" {
		driver = "local"
	}

	isSame := existing.Driver == driver && maps.Equal(existing.Options, req.DriverOpts) &&
		hasVolumeLabels(existing.Labels, req.Labels)
	if isSame {
		return nil
	}

	return rerrors.Wrap(user_errors.ErrVolumeOptionsConflict, req.Name)
}

func hasVolumeLabels(actual, required map[string]string) bool {
	for key, value := range required {
		actualValue, exists := actual[key]
		if !exists || actualValue != value {
			return false
		}
	}

	return true
}
