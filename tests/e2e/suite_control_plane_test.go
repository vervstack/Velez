//go:build e2e_full

package e2e

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
	pb "go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/storage/environments"
)

type ControlPlaneSuite struct {
	suite.Suite

	plane Plane
}

func (s *ControlPlaneSuite) Test_ListEnvironments_ReturnsSingleDefault() {
	t := s.T()
	t.Parallel()
	env := s.plane.NewEnvironment(t)
	req := &pb.ListEnvironments_Request{}
	resp, err := env.ControlPlaneClient().ListEnvironments(t.Context(), req)
	require.NoError(t, err)
	require.Len(t, resp.GetEnvironments(), 1)
	require.Equal(t, environments.DefaultEnvironmentName, resp.GetEnvironments()[0].GetName())
}

func Test_ControlPlane(t *testing.T) {
	t.Parallel()
	RunPlaneSuite(t, Planes, func(plane Plane) suite.TestingSuite {
		return &ControlPlaneSuite{plane: plane}
	})
}
