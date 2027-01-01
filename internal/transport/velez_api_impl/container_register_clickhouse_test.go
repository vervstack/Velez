package velez_api_impl

import (
	"testing"

	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

func Test_ClickhouseRoleChangeRejectedInValidateRecreateFree(t *testing.T) {
	t.Parallel()

	unsupported := user_errors.ErrClickhouseRoleInvalid
	chReq := &velez_api.RegisterContainer_Request{
		Pattern: &velez_api.RegisterContainer_Request_Clickhouse{
			Clickhouse: &velez_api.RegisterContainer_Request_ClickhousePattern{InstanceName: "ch1"},
		},
	}

	err := validateRecreateFreeRequest(chReq, unsupported, false)
	require.ErrorIs(t, err, unsupported)

	couchReq := &velez_api.RegisterContainer_Request{
		Pattern: &velez_api.RegisterContainer_Request_Couchdb{
			Couchdb: &velez_api.RegisterContainer_Request_CouchdbPattern{InstanceName: "c1"},
		},
	}

	err = validateRecreateFreeRequest(couchReq, unsupported, false)
	require.NoError(t, err)
}

func Test_ApplyAndValidateClickhousePattern(t *testing.T) {
	t.Parallel()

	badPassReq := &velez_api.RegisterContainer_Request{
		ServiceName: "custom-name",
		Pattern: &velez_api.RegisterContainer_Request_Clickhouse{
			Clickhouse: &velez_api.RegisterContainer_Request_ClickhousePattern{InstanceName: "ch_demo"},
		},
	}
	err := validateRegisterPatterns(badPassReq)
	require.NoError(t, err)

	payload := &velez_api.RegisterContainerTaskPayload{}
	applyClickhousePattern(payload, badPassReq)
	require.Equal(t, velez_api.ServicePattern_SERVICE_PATTERN_CLICKHOUSE, payload.GetPattern())
	require.Equal(t, "clickhouse_ch_demo", payload.GetServiceName())
	require.Equal(t, "ch_demo", payload.GetClickhouseInstanceName())
	require.Equal(t, domain.ClickhouseAdminUserDefault, payload.GetClickhouseAdminUsername())
	require.Equal(t, "custom-name", badPassReq.GetServiceName())

	badUser := "9bad user"

	err = validateRegisterPatterns(&velez_api.RegisterContainer_Request{
		ServiceName: "clickhouse_ok",
		Pattern: &velez_api.RegisterContainer_Request_Clickhouse{
			Clickhouse: &velez_api.RegisterContainer_Request_ClickhousePattern{InstanceName: "ok", AdminUsername: &badUser},
		},
	})
	require.ErrorIs(t, err, user_errors.ErrClickhouseAdminUserInvalid)

	err = validateRegisterPatterns(&velez_api.RegisterContainer_Request{
		Pattern: &velez_api.RegisterContainer_Request_Clickhouse{
			Clickhouse: &velez_api.RegisterContainer_Request_ClickhousePattern{InstanceName: "BAD NAME"},
		},
	})
	require.Error(t, err)

	lbls := map[string]string{
		labels.VervServiceLabel: payload.GetServiceName(), labels.ClickhouseInstanceLabel: payload.GetServiceName(),
	}
	require.True(t, domain.IsClickhouseContainer(lbls, payload.GetServiceName()))
}
