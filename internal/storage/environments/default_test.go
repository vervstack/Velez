package environments

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDefaultStorage_IgnoresRequestedName(t *testing.T) {
	s := NewDefault("node-a")
	env, err := s.GetEnvironmentByName(context.Background(), "STAGE")
	require.NoError(t, err)
	require.Equal(t, DefaultEnvironmentName, env.Name)
	require.Equal(t, "node-a", env.Suffix)
}
