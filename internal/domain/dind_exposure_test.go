package domain

import (
	"testing"

	"github.com/stretchr/testify/require"
	"go.vervstack.ru/Velez/internal/api/server/velez_api"
)

func Test_DindExposure_Ports(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		ranges  []*velez_api.DindPortRange
		exposed bool
		host    uint32
		count   int
		invalid bool
	}{
		{name: "inner", ranges: []*velez_api.DindPortRange{{FromPort: 80, ToPort: 81}}, count: 2},
		{name: "socket", exposed: true, host: 5000, count: 1},
		{name: "both", ranges: []*velez_api.DindPortRange{{FromPort: 80, ToPort: 80}}, exposed: true, host: 5000, count: 2},
		{name: "overlap", ranges: []*velez_api.DindPortRange{
			{FromPort: 80, ToPort: 81}, {FromPort: 81, ToPort: 82},
		}, invalid: true},
		{name: "socket overlap", ranges: []*velez_api.DindPortRange{{FromPort: 80, ToPort: 81}},
			exposed: true, host: 80, invalid: true},
		{name: "cap", ranges: []*velez_api.DindPortRange{{FromPort: 1, ToPort: 501}}, invalid: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ports, reason := BuildDindPublishedPorts(tc.ranges, tc.exposed, tc.host)
			if tc.invalid {
				require.NotEmpty(t, reason)

				return
			}

			require.Empty(t, reason)
			require.Len(t, ports, tc.count)
		})
	}
}
func Test_DindExposure_Labels(t *testing.T) {
	t.Parallel()

	ranges := []*velez_api.DindPortRange{{FromPort: 9000, ToPort: 9001}, {FromPort: 80, ToPort: 80}}
	encoded := FormatDindPortRanges(ranges)
	require.Equal(t, "80,9000-9001", encoded)

	parsed, err := ParseDindPortRanges(encoded)
	require.NoError(t, err)
	require.Equal(t, encoded, FormatDindPortRanges(parsed))

	labels := DindExposureLabels(true, 5000, ranges)
	exposed, port, decoded := ParseDindExposureLabels(labels)
	require.True(t, exposed)
	require.Equal(t, uint32(5000), port)
	require.Equal(t, encoded, FormatDindPortRanges(decoded))

	exposed, port, decoded = ParseDindExposureLabels(nil)
	require.False(t, exposed)
	require.Zero(t, port)
	require.Nil(t, decoded)

	_, err = ParseDindPortRanges("1-2,2-3")
	require.Error(t, err)
}

func Test_DindExposure_AutoSocketPort(t *testing.T) {
	t.Parallel()

	ports, reason := BuildDindPublishedPorts(nil, true, 0)
	require.Empty(t, reason)
	require.Len(t, ports, 1)
	require.Equal(t, uint32(2375), ports[0].GetServicePortNumber())
	require.Nil(t, ports[0].ExposedTo)
}
