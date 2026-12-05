//go:build e2e_full

package e2e

import (
	"database/sql"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/stretchr/testify/require"
	"go.vervstack.ru/Velez/internal/domain"
)

const (
	containersInventorySuffix = "e2e-inv"
	containersInventoryName   = "e2e_inventory_plain"
	containersInventoryEnv    = "E2E_INVENTORY_VALUE=present"
	containersInventorySvc    = "e2e_inventory_service"
)

func Test_ContainersInventoryObservedRow(t *testing.T) {
	t.Parallel()

	for _, plane := range Planes {
		plane := plane
		t.Run(plane.Name(), func(t *testing.T) {
			t.Parallel()

			env, _ := enableStatefullPgUnderDind(t, plane, containersInventorySuffix+"-"+dockerSafeToken(plane.Name()))
			name := containersInventoryName + "_" + dockerSafeToken(plane.Name())
			labelsMap := map[string]string{testCaseNameLabel: t.Name()}
			ensureImagePresent(t, env.DockerClient(), NginxAlpineImage)
			cfg := &container.Config{Image: NginxAlpineImage, Env: []string{containersInventoryEnv}, Labels: labelsMap}
			hostCfg := &container.HostConfig{}
			created, err := env.DockerClient().ContainerCreate(t.Context(), cfg, hostCfg, nil, nil, name)
			require.NoError(t, err)
			t.Cleanup(func() { removeForeignContainer(env.DockerClient(), name, "") })
			err = env.DockerClient().ContainerStart(t.Context(), created.ID, container.StartOptions{})
			require.NoError(t, err)

			db := env.clusterDb(t)
			const rowQuery = `SELECT node_id, name, image, status, runtime, deployment_id, updated_at FROM velez.containers WHERE docker_id = $1`
			var nodeID int32
			var rowName, image, status string
			var runtimeData []byte
			var deploymentID sql.NullInt64
			var updatedAt time.Time
			require.Eventually(t, func() bool {
				err = db.QueryRowContext(t.Context(), rowQuery, created.ID).Scan(&nodeID, &rowName, &image, &status, &runtimeData, &deploymentID, &updatedAt)
				return err == nil
			}, 45*time.Second, 250*time.Millisecond)
			require.Equal(t, domain.SelfNodeId, nodeID)
			require.Equal(t, name, rowName)
			require.Equal(t, NginxAlpineImage, image)
			require.Equal(t, "running", status)
			var runtimeSnapshot map[string]json.RawMessage
			require.NoError(t, json.Unmarshal(runtimeData, &runtimeSnapshot))
			var runtimeEnv []string
			require.NoError(t, json.Unmarshal(runtimeSnapshot["env"], &runtimeEnv))
			require.Contains(t, runtimeEnv, containersInventoryEnv)

			listReq := newListContainersRequest()
			listResp, err := env.VelezApiClient().ListContainers(t.Context(), listReq)
			require.NoError(t, err)
			var found bool
			for _, listed := range listResp.GetContainers() {
				if listed.GetId() == created.ID {
					found = true
					require.Equal(t, name, listed.GetName())
					require.Equal(t, nodeIDString(nodeID), listed.GetNodeId())
					require.NotEmpty(t, listed.GetNodeName())
				}
			}
			require.True(t, found, "cluster ListContainers omitted observed container")

			serviceName := containersInventorySvc + "_" + strings.ReplaceAll(dockerSafeToken(plane.Name()), "-", "_")
			_, err = env.ServiceApiClient().CreateService(t.Context(), newPlainServiceCreateRequest(serviceName))
			require.NoError(t, err)
			_, err = env.ServiceApiClient().CreateDeploy(t.Context(), newPlainServiceDeployRequest(t, serviceName))
			require.NoError(t, err)
			require.Eventually(t, func() bool {
				var dockerID string
				return db.QueryRowContext(t.Context(), `SELECT docker_id FROM velez.containers WHERE name = $1 AND deployment_id IS NOT NULL`, serviceName).Scan(&dockerID) == nil
			}, runnerRedeployTimeout, dindReadyTick)

			// With unchanged Docker inspection data, worker upsert must leave timestamp unchanged.
			stableAt := updatedAt
			// App worker ticks every 30 seconds; wait past one tick to verify its no-op update path.
			time.Sleep(35 * time.Second)
			var stableAgain time.Time
			err = db.QueryRowContext(t.Context(), `SELECT updated_at FROM velez.containers WHERE docker_id = $1`, created.ID).Scan(&stableAgain)
			require.NoError(t, err)
			require.Equal(t, stableAt, stableAgain)

			err = env.DockerClient().ContainerRemove(t.Context(), created.ID, container.RemoveOptions{Force: true})
			require.NoError(t, err)
			require.Eventually(t, func() bool {
				err = db.QueryRowContext(t.Context(), `SELECT 1 FROM velez.containers WHERE docker_id = $1`, created.ID).Scan(new(int))
				return err == sql.ErrNoRows
			}, 45*time.Second, 250*time.Millisecond)
		})
	}
}

func nodeIDString(nodeID int32) string {
	return strconv.FormatInt(int64(nodeID), 10)
}
