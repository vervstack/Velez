package jobs

import (
	"testing"

	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/storage"
)

type clickhouseChainStorage struct {
	storage.Storage
}

func (clickhouseChainStorage) IsStatefull() bool { return false }

func Test_ClickhouseRegisterJobChainOrder(t *testing.T) {
	t.Parallel()

	h := &registerContainerHandler{dataStorage: clickhouseChainStorage{}}
	payload := &velez_api.RegisterContainerTaskPayload{
		Pattern:                      velez_api.ServicePattern_SERVICE_PATTERN_CLICKHOUSE,
		ServiceName:                  "clickhouse_onb",
		ClickhouseInstanceName:       "onb",
		ClickhouseAdminUsername:      domain.ClickhouseAdminUserDefault,
		ClickhousePendingSecretOwner: "entity-1",
		IsOnboardOptionsRecorded:     true,
	}

	chain := h.BuildJobs(payload)
	names := make([]string, 0, len(chain))

	for _, nj := range chain {
		names = append(names, nj.Name)
	}

	indexOf := func(target string) int {
		for i, name := range names {
			if name == target {
				return i
			}
		}

		return -1
	}

	inspectIdx := indexOf("inspect_container")
	verifyIdx := indexOf("verify_clickhouse_login")
	recreateIdx := indexOf("recreate_with_labels")
	configureIdx := indexOf("configure_clickhouse_onboard")
	syncIdx := indexOf("sync_addresses")

	require.Greater(t, inspectIdx, 0)
	require.Greater(t, verifyIdx, inspectIdx)
	require.Greater(t, recreateIdx, verifyIdx)
	require.Greater(t, configureIdx, recreateIdx)
	require.Greater(t, syncIdx, configureIdx)

	genericPayload := &velez_api.RegisterContainerTaskPayload{ServiceName: "plain", IsOnboardOptionsRecorded: true}
	genericChain := h.BuildJobs(genericPayload)

	for _, nj := range genericChain {
		require.NotEqual(t, "verify_clickhouse_login", nj.Name)
		require.NotEqual(t, "configure_clickhouse_onboard", nj.Name)
	}
}

func Test_ClickhouseOnboardEnvBuilderPure(t *testing.T) {
	t.Parallel()

	env := clickhouseCredentialsEnv(domain.ClickhouseAdminUserDefault, "pw")
	require.Equal(t, domain.ClickhouseAdminUserDefault, env["CLICKHOUSE_USER"])
	require.Equal(t, "pw", env["CLICKHOUSE_PASSWORD"])
	require.Equal(t, "1", env["CLICKHOUSE_DEFAULT_ACCESS_MANAGEMENT"])

	read, err := readPendingClickhouseOnboardPassword(t.Context(), nil, "")
	require.NoError(t, err)
	require.Empty(t, read)
}
