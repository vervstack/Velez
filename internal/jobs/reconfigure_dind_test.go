package jobs

import (
	"testing"

	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
)

func Test_BuildDindUpgradeReq(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		target  dindTargetExposure
		exposed bool
		count   int
		ranges  string
	}{
		{
			name: "exposed",
			target: dindTargetExposure{exposed: true, socketPort: 2376, ranges: []*velez_api.DindPortRange{
				{FromPort: 8000, ToPort: 8001},
			}},
			exposed: true, count: 3, ranges: "8000-8001",
		},
		{name: "private", target: dindTargetExposure{}, count: 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			req := buildDindUpgradeReq("test", tc.target)
			require.NotNil(t, req.PortsOverride)
			require.Len(t, req.PortsOverride, tc.count)
			require.Len(t, req.LabelOverrides, 3)
			require.Equal(t, tc.ranges, req.LabelOverrides[labels.DindPortRangesLabel])

			if tc.exposed {
				require.Equal(t, domain.DindMTLSDaemonCommand, *req.CommandOverride)
				require.False(t, req.ClearCommand)
				require.Len(t, req.ExtraVolumes, 1)
				require.Equal(t, domain.DindCertsVolumeName("test"), req.ExtraVolumes[0].GetVolumeName())
				require.Equal(t, "/etc/docker/certs", req.ExtraVolumes[0].GetContainerPath())
				require.Equal(t, "true", req.LabelOverrides[labels.DindSocketExposedLabel])
				require.Equal(t, "2376", req.LabelOverrides[labels.DindSocketHostPortLabel])
				require.Equal(t, uint32(8000), req.PortsOverride[0].GetServicePortNumber())
				require.Equal(t, uint32(8001), req.PortsOverride[1].GetServicePortNumber())
				require.Equal(t, uint32(2375), req.PortsOverride[2].GetServicePortNumber())
				require.Equal(t, uint32(2376), req.PortsOverride[2].GetExposedTo())
			} else {
				require.Nil(t, req.CommandOverride)
				require.True(t, req.ClearCommand)
				require.Nil(t, req.ExtraVolumes)
				require.Equal(t, "false", req.LabelOverrides[labels.DindSocketExposedLabel])
				require.Empty(t, req.LabelOverrides[labels.DindSocketHostPortLabel])
			}
		})
	}
}
