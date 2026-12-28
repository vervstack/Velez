//go:build e2e_full

package e2e

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/storage/environments"
)

type EnvironmentsSuite struct {
	suite.Suite
	plane Plane
}

func (s *EnvironmentsSuite) Test_SingleEnvironment() {
	t := s.T()
	t.Parallel()
	const suffix = "e2eprod"
	env := s.plane.NewEnvironment(t, WithContainerSuffix(suffix))
	listReq := &velez_api.ListEnvironments_Request{}
	list, err := env.ControlPlaneClient().ListEnvironments(t.Context(), listReq)
	require.NoError(t, err)
	require.Len(t, list.GetEnvironments(), 1)
	require.Equal(t, environments.DefaultEnvironmentName, list.GetEnvironments()[0].GetName())
	createEnvReq := &velez_api.CreateEnvironment_Request{Name: "staging"}
	_, err = env.ControlPlaneClient().CreateEnvironment(t.Context(), createEnvReq)
	require.Error(t, err)
	list, err = env.ControlPlaneClient().ListEnvironments(t.Context(), listReq)
	require.NoError(t, err)
	require.Len(t, list.GetEnvironments(), 1)
	require.Equal(t, environments.DefaultEnvironmentName, list.GetEnvironments()[0].GetName())
	createReq := &velez_api.CreateSmerd_Request{Name: "e2e_env_default", ImageName: HelloWorldAppImage, IgnoreConfig: true, Environment: "staging"}
	created := env.CreateSmerd(t, createReq)
	require.Equal(t, suffix, created.GetLabels()[labels.SuffixLabel])
	smerdsReq := &velez_api.ListSmerds_Request{Environment: "staging", Label: map[string]string{testCaseNameLabel: t.Name()}}
	smerds := env.ListSmerds(t, t.Context(), smerdsReq)
	require.Len(t, smerds.GetSmerds(), 1)
	require.Equal(t, created.GetUuid(), smerds.GetSmerds()[0].GetUuid())
}

func Test_Environments(t *testing.T) {
	t.Parallel()
	RunPlaneSuite(t, Planes, func(plane Plane) suite.TestingSuite {
		return &EnvironmentsSuite{plane: plane}
	})
}
