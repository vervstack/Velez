package velez_api_impl

import (
	"context"
	"strings"

	"go.redsock.ru/rerrors"
	"google.golang.org/protobuf/proto"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

func redisRegisterBareName(serviceName string) string {
	return strings.TrimPrefix(serviceName, labels.RedisNamePrefix)
}

func validateRedisPattern(redisPattern *velez_api.RegisterContainer_Request_RedisPattern) error {
	if redisPattern == nil {
		return rerrors.Wrap(user_errors.ErrRedisRequestRequired)
	}

	_, err := domain.RedisBareName(redisPattern.GetInstanceName())
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func applyRedisPattern(payload *velez_api.RegisterContainerTaskPayload, req *velez_api.RegisterContainer_Request) {
	redisPattern := req.GetRedis()
	if redisPattern == nil {
		return
	}

	bare := redisRegisterBareName(redisPattern.GetInstanceName())
	serviceName := labels.RedisNamePrefix + bare

	payload.Pattern = velez_api.ServicePattern_SERVICE_PATTERN_REDIS
	payload.RedisInstanceName = bare
	payload.ServiceName = serviceName
}

func (impl *Impl) putPendingRegisterPasswords(
	ctx context.Context, payload *velez_api.RegisterContainerTaskPayload, owner string,
	req *velez_api.RegisterContainer_Request,
) error {
	err := impl.putPendingCouchdbPassword(ctx, req)
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = impl.putPendingClickhousePassword(ctx, payload, owner, req)
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = impl.putPendingRedisPassword(ctx, payload, owner, req)
	if err != nil {
		impl.dropPendingRedisPassword(ctx, owner)

		return rerrors.Wrap(err)
	}

	return nil
}

func (impl *Impl) putPendingRedisPassword(
	ctx context.Context, payload *velez_api.RegisterContainerTaskPayload, owner string,
	req *velez_api.RegisterContainer_Request,
) error {
	if req.GetRedis() == nil {
		return nil
	}

	payload.RedisPendingSecretOwner = owner

	password := req.GetRedis().GetAdminPassword()
	if password == "" {
		return nil
	}

	err := impl.secrets.Put(ctx, domain.RedisPendingPasswordSecretRef(owner), password)
	if err != nil {
		return rerrors.Wrap(err, "error storing pending redis admin password")
	}

	return nil
}

func (impl *Impl) dropPendingRedisPassword(ctx context.Context, owner string) {
	if owner == "" {
		return
	}

	_ = impl.secrets.Delete(ctx, domain.RedisPendingPasswordSecretRef(owner))
}

func normalizeRedisRegisterRequest(req *velez_api.RegisterContainer_Request) *velez_api.RegisterContainer_Request {
	if req.GetRedis() == nil {
		return req
	}

	serviceName, err := domain.RedisServiceName(req.GetRedis().GetInstanceName())
	if err != nil {
		return req
	}

	cloned, ok := proto.Clone(req).(*velez_api.RegisterContainer_Request)
	if !ok {
		return req
	}

	cloned.ServiceName = serviceName

	return cloned
}
