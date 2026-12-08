package vervonomicon

import (
	"testing"

	"github.com/stretchr/testify/require"

	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
)

func TestWithNetworks(t *testing.T) {
	t.Parallel()

	files := map[string][]byte{
		indexFileName:         []byte("version: '1'\nservice:\n  name: app\n"),
		defaultDeploymentFile: []byte("# keep me\napp:\n  image: app:v1\n"),
	}

	networks := []verv.Network{
		{Type: verv.NetworkTypeDocker, Name: testDockerNetwork, Aliases: []string{testApiAlias}},
		{Type: verv.NetworkTypeVcn, Name: testVcnNetwork},
	}

	updated, err := WithNetworks(files, "", networks)
	require.NoError(t, err)
	require.Contains(t, string(updated[defaultDeploymentFile]), "# keep me")

	descriptor, err := Parse(updated)
	require.NoError(t, err)
	require.Equal(t, "app:v1", descriptor.Deployment.App.Image)
	require.Equal(t, networks, descriptor.Deployment.Networks)

	replacement := []verv.Network{{Type: verv.NetworkTypeDocker, Name: "other"}}

	updated, err = WithNetworks(updated, "", replacement)
	require.NoError(t, err)

	descriptor, err = Parse(updated)
	require.NoError(t, err)
	require.Equal(t, replacement, descriptor.Deployment.Networks)

	require.Equal(t, "# keep me\napp:\n  image: app:v1\n", string(files[defaultDeploymentFile]))
}

func TestWithNetworksEnvironmentOverlay(t *testing.T) {
	t.Parallel()

	files := map[string][]byte{
		indexFileName:          []byte("version: '1'\nservice:\n  name: app\n"),
		defaultDeploymentFile:  []byte("app:\n  image: app:v1\n"),
		"prod/deployment.yaml": []byte("app:\n  image: app:v2\n"),
	}

	networks := []verv.Network{{Type: verv.NetworkTypeDocker, Name: "prodnet"}}

	updated, err := WithNetworks(files, "prod", networks)
	require.NoError(t, err)

	descriptor, err := MergeEnvironment(updated, "prod")
	require.NoError(t, err)
	require.Equal(t, networks, descriptor.Deployment.Networks)

	_, hasBase := updated[defaultDeploymentFile]
	require.True(t, hasBase)
	require.Equal(t, files[defaultDeploymentFile], updated[defaultDeploymentFile])
}

func TestUpsertNetwork(t *testing.T) {
	t.Parallel()

	base := []verv.Network{
		{Type: verv.NetworkTypeDocker, Name: testDockerNetwork, Aliases: []string{"a"}},
		{Type: verv.NetworkTypeVcn, Name: testVcnNetwork},
	}

	added := UpsertNetwork(base, verv.Network{Type: verv.NetworkTypeDocker, Name: "extra"})
	require.Len(t, added, 3)
	require.Len(t, base, 2)

	replacement := verv.Network{Type: verv.NetworkTypeDocker, Name: testDockerNetwork, Aliases: []string{"b"}}
	replaced := UpsertNetwork(base, replacement)
	require.Len(t, replaced, 2)
	require.Equal(t, []string{"b"}, replaced[0].Aliases)
	require.Equal(t, []string{"a"}, base[0].Aliases)

	sameNameOtherType := UpsertNetwork(base, verv.Network{Type: verv.NetworkTypeDocker, Name: testVcnNetwork})
	require.Len(t, sameNameOtherType, 3)
}

func TestRemoveNetwork(t *testing.T) {
	t.Parallel()

	base := []verv.Network{
		{Type: verv.NetworkTypeDocker, Name: testDockerNetwork},
		{Type: verv.NetworkTypeVcn, Name: testVcnNetwork},
	}

	out := RemoveNetwork(base, verv.NetworkTypeDocker, testDockerNetwork)
	require.Equal(t, []verv.Network{{Type: verv.NetworkTypeVcn, Name: testVcnNetwork}}, out)
	require.Len(t, base, 2)

	out = RemoveNetwork(base, verv.NetworkTypeVcn, testDockerNetwork)
	require.Equal(t, base, out)
}
