package register_preview

import (
	"testing"

	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain/labels"
)

func TestRegisteredLabelsRedis(t *testing.T) {
	t.Parallel()

	got := RegisteredLabels("redis_cache", velez_api.ServicePattern_SERVICE_PATTERN_REDIS)
	require.Equal(t, "redis_cache", got[labels.RedisInstanceLabel])
	require.Equal(t, "cache", got[labels.RedisGroupLabel])
	require.Equal(t, "master", got[labels.RedisRoleLabel])
	require.Equal(t, "redis_cache", got[labels.VervServiceLabel])
	require.Equal(t, "cache", got[labels.DisplayNameLabel])
}
