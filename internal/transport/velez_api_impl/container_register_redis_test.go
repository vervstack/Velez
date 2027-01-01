package velez_api_impl

import (
	"testing"

	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

func Test_ValidateRedisPattern(t *testing.T) {
	t.Parallel()

	barePattern := &velez_api.RegisterContainer_Request_RedisPattern{InstanceName: "cache"}
	fullPattern := &velez_api.RegisterContainer_Request_RedisPattern{InstanceName: "redis_cache"}
	emptyPattern := &velez_api.RegisterContainer_Request_RedisPattern{}

	require.NoError(t, validateRedisPattern(barePattern))
	require.NoError(t, validateRedisPattern(fullPattern))
	require.ErrorIs(t, validateRedisPattern(nil), user_errors.ErrRedisRequestRequired)
	require.ErrorIs(t, validateRedisPattern(emptyPattern), user_errors.ErrInvalidInstanceName)
}

func Test_ApplyRedisPatternAndNormalize_DoNotMutateCaller(t *testing.T) {
	t.Parallel()

	pw := "admin-pw"
	req := &velez_api.RegisterContainer_Request{
		ContainerId: "abc123",
		ServiceName: "caller-supplied",
		Pattern: &velez_api.RegisterContainer_Request_Redis{
			Redis: &velez_api.RegisterContainer_Request_RedisPattern{
				InstanceName: "cache", AdminPassword: &pw,
			},
		},
	}

	payload := &velez_api.RegisterContainerTaskPayload{}
	applyRedisPattern(payload, req)

	require.Equal(t, velez_api.ServicePattern_SERVICE_PATTERN_REDIS, payload.GetPattern())
	require.Equal(t, "cache", payload.GetRedisInstanceName())
	require.Equal(t, "redis_cache", payload.GetServiceName())

	normalized := normalizeRedisRegisterRequest(req)
	require.Equal(t, "redis_cache", normalized.GetServiceName())
	require.Equal(t, "caller-supplied", req.GetServiceName())
	require.Equal(t, "cache", req.GetRedis().GetInstanceName())
}

func Test_RegisteredLabelsRedisExact(t *testing.T) {
	t.Parallel()

	require.Equal(t, labels.RedisInstanceLabel, "velez.redis")
}
