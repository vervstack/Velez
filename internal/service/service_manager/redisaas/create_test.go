package redisaas

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
)

func Test_buildAddRedisNodePayload_ScrubsPasswordAndDoesNotMutateRequest(t *testing.T) {
	t.Parallel()

	target := "redis_master"
	srcPw := "external-source-secret"
	req := &velez_api.AddRedisNode_Request{
		Name:                 "redis_replica",
		TargetName:           &target,
		SourcePassword:       &srcPw,
		SourceMasterEndpoint: ptrStringRedis("10.1.2.3:6379"),
	}

	payload, err := buildAddRedisNodePayload(req, "replica", "PROD", "master", "master", "master")
	require.NoError(t, err)

	require.Empty(t, payload.GetRequest().GetSourcePassword())

	raw, err := json.Marshal(payload)
	require.NoError(t, err)
	require.NotContains(t, string(raw), srcPw)
	require.NotContains(t, string(raw), "source_password")

	require.Equal(t, "external-source-secret", req.GetSourcePassword())
	require.Equal(t, "redis_replica", req.GetName())
	require.Equal(t, "redis_master", req.GetTargetName())
}

func ptrStringRedis(v string) *string { return &v }
