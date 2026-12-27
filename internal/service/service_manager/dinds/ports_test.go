package dinds

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func Test_ExpandPorts_Validation(t *testing.T) {
	socket := uint32(80)
	cases := []struct {
		name   string
		ranges []portRange
		socket *uint32
		want   []uint32
		reason string
	}{
		{name: "single and range", ranges: []portRange{{80, 80}, {100, 102}}, want: []uint32{80, 100, 101, 102}},
		{name: "zero", ranges: []portRange{{0, 1}}, reason: invalidPortRangeReason},
		{name: "reversed", ranges: []portRange{{2, 1}}, reason: invalidPortRangeReason},
		{name: "too high", ranges: []portRange{{65535, 65536}}, reason: invalidPortRangeReason},
		{name: "overlap", ranges: []portRange{{1, 2}, {2, 3}}, reason: "port ranges overlap"},
		{name: "too many", ranges: []portRange{{1, 501}}, reason: "a DinD may expose at most 500 ports"},
		{name: "socket overlap", ranges: []portRange{{80, 80}}, socket: &socket, reason: "socket port overlaps a port range"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ports, reason := expandPorts(tc.ranges, tc.socket)
			require.Equal(t, tc.reason, reason)

			if tc.reason == "" {
				require.Equal(t, tc.want, ports)
			}
		})
	}
}

func Test_OccupiedRequestedPorts_DeduplicatesAndSorts(t *testing.T) {
	requested := []uint32{80, 443, 8080, 80}
	occupied := []uint32{8080, 8080, 22}
	otherDinds := []uint32{80, 8080}
	ports := occupiedRequestedPorts(requested, occupied, otherDinds)
	require.Equal(t, []uint32{80, 8080}, ports)
}

func TestSubtractPorts(t *testing.T) {
	t.Parallel()

	occupied := []uint32{80, 443, 8080, 443}
	remove := []uint32{443, 1234}
	require.Equal(t, []uint32{80, 8080}, subtractPorts(occupied, remove))
	require.Equal(t, []uint32{80, 443, 8080, 443}, occupied)
}
