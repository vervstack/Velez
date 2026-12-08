package vervonomicon

import (
	"testing"

	"github.com/stretchr/testify/require"

	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
)

func Test_EnvAndPublishedOverlayRoundTrip(t *testing.T) {
	const tokenKey = "TOKEN"

	files := map[string][]byte{
		indexFileName: []byte("version: '1'\nservice:\n  name: app\n"),
		defaultDeploymentFile: []byte("app:\n  image: example\nenv:\n  REMOVE:\n    value: old\n" +
			"  TOKEN:\n    verv_variable: TOKEN\npublished:\n  - host: 8080\n    container: 80\n    proto: tcp\n"),
	}
	ref := tokenKey
	env := map[string]verv.EnvEntry{tokenKey: {VervVariable: &ref}}
	updated, err := WithEnv(files, "prod", env)
	require.NoError(t, err)

	ports := []verv.PublishedPort{}

	updated, err = WithPublished(updated, "prod", ports)
	require.NoError(t, err)

	descriptor, err := MergeEnvironment(updated, "prod")
	require.NoError(t, err)
	require.NotNil(t, descriptor.Deployment.Env)
	require.Equal(t, env, *descriptor.Deployment.Env)
	require.NotNil(t, descriptor.Deployment.Published)
	require.Empty(t, *descriptor.Deployment.Published)

	original, err := MergeEnvironment(updated, "")
	require.NoError(t, err)
	require.Contains(t, *original.Deployment.Env, "REMOVE")
	require.Len(t, *original.Deployment.Published, 1)
}
