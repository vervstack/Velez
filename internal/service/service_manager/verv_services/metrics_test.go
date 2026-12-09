package verv_services

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain/labels"
)

func Test_ExcludeSidecars(t *testing.T) {
	root := &velez_api.Smerd{
		Name:   webUiTestService,
		Labels: map[string]string{labels.VervServiceLabel: webUiTestService},
	}
	sidecar := &velez_api.Smerd{
		Name: webUiTestService + "-vcn",
		Labels: map[string]string{
			labels.VervServiceLabel: webUiTestService,
			labels.Sidecar:          strconv.FormatBool(true),
		},
	}
	noLabels := &velez_api.Smerd{Name: "plain"}

	got := excludeSidecars([]*velez_api.Smerd{root, sidecar, noLabels})

	require.Equal(t, []*velez_api.Smerd{root, noLabels}, got)
}

func Test_ExcludeSidecars_Empty(t *testing.T) {
	require.Empty(t, excludeSidecars(nil))
}
