package vervonomicon

import (
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/go-connections/nat"
	"github.com/stretchr/testify/require"

	pb "go.vervstack.ru/Velez/internal/api/server/velez_api"
	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
)

func Test_addPorts_UnpublishedIsNotExportedNotUnsupported(t *testing.T) {
	t.Parallel()

	port := nat.Port("5984/tcp")
	ns := &container.NetworkSettings{}

	ns.Ports = nat.PortMap{port: {{HostPort: "5984"}}}

	info := container.InspectResponse{NetworkSettings: ns}

	blocks := &onboardBlocks{}
	blocks.addPorts(info, verv.Descriptor{})
	require.Len(t, blocks.items, 1)
	require.Equal(t, pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_NOT_EXPORTED, blocks.items[0].GetStatus())

	published := []verv.PublishedPort{{Host: 5984, Container: 5984, Proto: "tcp"}}

	blocks = &onboardBlocks{}

	blocks.addPorts(info, verv.Descriptor{Deployment: verv.Deployment{Published: &published}})
	require.Len(t, blocks.items, 1)
	require.Equal(t, pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_MAPPED, blocks.items[0].GetStatus())
}
