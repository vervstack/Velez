package container_runtime

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestResolverUsesDefaultSuffixForEveryEnvironment(t *testing.T) {
	resolver := NewResolver(nil, "", nil, nil, WithDefaultSuffix("node"))
	for _, name := range []string{"", "PROD", "production", "staging"} {
		resolved, err := resolver.Runtime(context.Background(), name)
		require.NoError(t, err)

		runtime, ok := resolved.(*dockerRuntime)
		require.True(t, ok)

		names, ok := runtime.resolver.(*labelSuffixResolver)
		require.True(t, ok)
		require.Equal(t, "node", names.suffix)
		require.Equal(t, "example_node", names.ContainerName("example"))
	}
}

func TestResolverPreservesUnsuffixedNames(t *testing.T) {
	resolver := NewResolver(nil, "", nil, nil)
	resolved, err := resolver.Runtime(context.Background(), "staging")
	require.NoError(t, err)

	runtime, ok := resolved.(*dockerRuntime)
	require.True(t, ok)

	names, ok := runtime.resolver.(*labelSuffixResolver)
	require.True(t, ok)
	require.Equal(t, "example", names.ContainerName("example"))
}
