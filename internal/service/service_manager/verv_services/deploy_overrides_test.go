package verv_services

import (
	"testing"

	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
)

func Test_DeployOverrides_Settings(t *testing.T) {
	t.Parallel()

	req := &velez_api.CreateSmerd_Request{}
	applyVolumeOverrides(req, nil)
	applyPortsOverride(req, nil)
	require.Nil(t, req.GetSettings())

	command := "run"
	applyCommandOverride(req, &command, false)
	require.Equal(t, &command, req.Command)
	applyCommandOverride(req, nil, false)
	require.Equal(t, &command, req.Command)
	applyCommandOverride(req, &command, true)
	require.Nil(t, req.Command)

	first := &velez_api.Volume{VolumeName: "data"}
	replacement := &velez_api.Volume{VolumeName: "data"}
	other := &velez_api.Volume{VolumeName: "secondary-volume"}
	applyVolumeOverrides(req, []*velez_api.Volume{first, other})
	applyVolumeOverrides(req, []*velez_api.Volume{replacement})
	applyVolumeOverrides(req, []*velez_api.Volume{replacement})
	require.Equal(t, []*velez_api.Volume{replacement, other}, req.GetSettings().GetVolumes())

	port := &velez_api.Port{}
	ports := []*velez_api.Port{port}
	applyPortsOverride(req, ports)

	ports[0] = nil

	require.Same(t, port, req.GetSettings().GetPorts()[0])
	applyPortsOverride(req, nil)
	require.Len(t, req.GetSettings().GetPorts(), 1)
	applyPortsOverride(req, []*velez_api.Port{})
	require.NotNil(t, req.GetSettings().GetPorts())
	require.Empty(t, req.GetSettings().GetPorts())
}
