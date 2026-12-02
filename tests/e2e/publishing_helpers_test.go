//go:build e2e_full

package e2e

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/docker/go-connections/nat"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	clusterenv "go.vervstack.ru/Velez/internal/cluster/env"
)

type publishingCase struct {
	name        string
	isPublished bool
	requested   *uint32
}

func publishingCases(explicit uint32) []publishingCase {
	return []publishingCase{
		{name: "explicit", isPublished: true, requested: proto.Uint32(explicit)},
		{name: "auto", isPublished: true},
		{name: "off"},
	}
}

func publishingInstanceName(prefix string, mode PlaneMode, caseName string) string {
	modeName := "sn"
	if mode == ModeCluster {
		modeName = "cl"
	}

	return prefix + "-" + modeName + "-" + caseName
}

func requirePublishingBinding(
	t *testing.T, env *TestEnvironment, serviceName string, port nat.Port, tc publishingCase,
) {
	t.Helper()

	info := inspectContainer(t, env, serviceName)
	require.NotNil(t, info.NetworkSettings)

	var environmentAliases []string

	for name, endpoint := range info.NetworkSettings.Networks {
		isEnvironmentNetwork := name == clusterenv.VervNetwork || strings.HasPrefix(name, clusterenv.VervNetwork+"_")
		if isEnvironmentNetwork && endpoint != nil && slices.Contains(endpoint.Aliases, serviceName) {
			environmentAliases = endpoint.Aliases
		}
	}

	require.Contains(t, environmentAliases, serviceName)

	bindings := info.NetworkSettings.Ports[port]
	if !tc.isPublished {
		require.Empty(t, bindings)

		return
	}

	require.NotEmpty(t, bindings)

	for _, binding := range bindings {
		require.NotEmpty(t, binding.HostPort)

		if tc.requested != nil {
			require.Equal(t, strconv.FormatUint(uint64(*tc.requested), 10), binding.HostPort)
		}
	}
}
