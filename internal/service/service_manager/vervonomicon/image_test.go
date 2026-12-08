package vervonomicon

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func Test_WithImage_PreservesDescriptorAndEnvironment(t *testing.T) {
	t.Parallel()

	files := map[string][]byte{
		"vervonomicon.yaml": []byte("version: '1'\nservice:\n  name: app\ndeployment: custom.yaml\n"),
		"custom.yaml":       []byte("app:\n  image: old\n  env:\n    HELLO: world\n"),
		"prod/custom.yaml":  []byte("app:\n  image: previous\n  command: run\n"),
	}
	updated, err := WithImage(files, "prod", "new")
	require.NoError(t, err)

	prod, err := MergeEnvironment(updated, "prod")
	require.NoError(t, err)
	require.Equal(t, "new", prod.Deployment.App.Image)
	require.Equal(t, "run", prod.Deployment.App.Command)
	require.Equal(t, "world", prod.Deployment.App.Env["HELLO"])

	original, err := MergeEnvironment(files, "prod")
	require.NoError(t, err)
	require.Equal(t, "previous", original.Deployment.App.Image)

	base, err := MergeEnvironment(updated, "")
	require.NoError(t, err)
	require.Equal(t, "old", base.Deployment.App.Image)
}
