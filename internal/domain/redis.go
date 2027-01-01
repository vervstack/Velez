package domain

import (
	"strings"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/domain/labels"
)

const (
	SecretScopeRedis                  = "redis"
	SecretScopeRedisOnboardingPending = "redis-onboarding-pending"
	SecretKeyRedisAdminPassword       = "admin_password"

	RedisAdminPasswordEnv   = "REDIS_PASSWORD"
	RedisDefaultPort        = 6379
	RedisSentinelPort       = 26379
	RedisSentinelMasterName = "velez-master"
	RedisSentinelImage      = "redis:7.4"
	RedisRoleMaster         = "master"
	RedisRoleReplica        = "replica"
	RedisResourceType       = "redis"
	RedisVolumeSuffix       = "-data"

	redisDownAfterMilliseconds   = 5000
	redisFailoverTimeout         = 20000
	redisParallelSyncs           = 1
	redisMinQuorum               = 1
	redisQuorumDivisor           = 2
	redisConfigQuoteSpecialChars = "\"\\\n\r\t"
)

// RedisBareName accepts either the service name or the bare instance name.
func RedisBareName(name string) (string, error) {
	bare := strings.TrimPrefix(name, labels.RedisNamePrefix)

	err := ValidateInstanceName(bare)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	return bare, nil
}

func RedisServiceName(name string) (string, error) {
	bare, err := RedisBareName(name)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	return labels.RedisNamePrefix + bare, nil
}

func RedisAdminPasswordSecretRef(owner string) SecretRef {
	return SecretRef{Scope: SecretScopeRedis, Owner: owner, Key: SecretKeyRedisAdminPassword}
}

func RedisPendingPasswordSecretRef(owner string) SecretRef {
	return SecretRef{Scope: SecretScopeRedisOnboardingPending, Owner: owner, Key: SecretKeyRedisAdminPassword}
}

func RedisGroupFromLabels(containerLabels map[string]string, bareName string) string {
	group := containerLabels[labels.RedisGroupLabel]
	if group != "" {
		return group
	}

	return bareName
}

func RedisRoleFromLabels(containerLabels map[string]string) string {
	role := containerLabels[labels.RedisRoleLabel]
	if role == RedisRoleReplica {
		return RedisRoleReplica
	}

	return RedisRoleMaster
}

func RedisSentinelQuorum(sentinelCount int) int {
	quorum := sentinelCount/redisQuorumDivisor + 1
	if quorum < redisMinQuorum {
		return redisMinQuorum
	}

	return quorum
}
