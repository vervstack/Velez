package domain

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRedisNamesAndSecrets(t *testing.T) {
	t.Parallel()

	for _, input := range []string{"cache", "redis_cache"} {
		bare, err := RedisBareName(input)
		require.NoError(t, err)
		require.Equal(t, "cache", bare)

		name, err := RedisServiceName(input)
		require.NoError(t, err)
		require.Equal(t, "redis_cache", name)
	}

	_, err := RedisBareName("redis_!")
	require.Error(t, err)
	require.Equal(t, "redis/cache/admin_password", RedisAdminPasswordSecretRef("cache").String())
	require.Equal(t, "redis-onboarding-pending/cache/admin_password", RedisPendingPasswordSecretRef("cache").String())
}
