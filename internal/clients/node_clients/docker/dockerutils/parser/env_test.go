package parser

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func Test_ToDockerEnv_PreservesValueAfterFirstEquals(t *testing.T) {
	t.Parallel()

	env := []string{"GARAGE_ADMIN_TOKEN=YQ==", "SETTING=key=value", "EMPTY=", "NO_DELIMITER"}
	want := map[string]string{
		"GARAGE_ADMIN_TOKEN": "YQ==",
		"SETTING":            "key=value",
		"EMPTY":              "",
	}

	got := ToDockerEnv(env)

	require.Equal(t, want, got)
}
