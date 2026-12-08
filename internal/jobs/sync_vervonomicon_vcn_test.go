package jobs

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
)

func TestMergeSidecarEnv(t *testing.T) {
	base := []string{"TS_USERSPACE=false", "OTHER=old", "TS_AUTHKEY=old"}
	override := []string{"OTHER=new", "ADDED=value", "TS_HOSTNAME=ignored", "TS_EXTRA_ARGS=ignored"}

	actual := mergeSidecarEnv(base, override)

	require.ElementsMatch(t, []string{"TS_USERSPACE=false", "OTHER=new", "ADDED=value"}, actual)
}

func TestVcnSidecarPayloadAuthKey(t *testing.T) {
	sidecar := verv.Sidecar{Vcn: &verv.SidecarVcn{IsAuthKeyRequired: true}}

	_, err := vcnSidecarPayload("app", sidecar, "")
	require.ErrorContains(t, err, "requires a supplied auth key")

	payload, err := vcnSidecarPayload("app", sidecar, "test-key")
	require.NoError(t, err)
	require.Equal(t, "test-key", payload.GetClientKey())

	encoded, err := yaml.Marshal(sidecar)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), "test-key")
}
