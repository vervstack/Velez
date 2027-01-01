package velez_api_impl

import (
	"context"
	"strings"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

func validateClickhousePattern(pattern *velez_api.RegisterContainer_Request_ClickhousePattern) error {
	if pattern == nil {
		return rerrors.Wrap(user_errors.ErrClickhouseRequestRequired)
	}

	_, _, err := domain.NormalizeClickhouseName(pattern.GetInstanceName())
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = domain.ValidateClickhouseAdminUsername(strings.TrimSpace(pattern.GetAdminUsername()))
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func applyClickhousePattern(payload *velez_api.RegisterContainerTaskPayload, req *velez_api.RegisterContainer_Request) {
	clickhousePattern := req.GetClickhouse()
	if clickhousePattern == nil {
		return
	}

	_, full, err := domain.NormalizeClickhouseName(clickhousePattern.GetInstanceName())
	if err != nil {
		return
	}

	bare := strings.TrimPrefix(full, labels.ClickhouseNamePrefix)
	adminUser := strings.TrimSpace(clickhousePattern.GetAdminUsername())

	if adminUser == "" {
		adminUser = domain.ClickhouseAdminUserDefault
	}

	payload.Pattern = velez_api.ServicePattern_SERVICE_PATTERN_CLICKHOUSE
	payload.ServiceName = full
	payload.ClickhouseInstanceName = bare
	payload.ClickhouseAdminUsername = adminUser
}

func (impl *Impl) putPendingClickhousePassword(
	ctx context.Context, payload *velez_api.RegisterContainerTaskPayload, entityId string,
	req *velez_api.RegisterContainer_Request,
) error {
	if req.GetClickhouse() == nil || req.GetClickhouse().GetAdminPassword() == "" {
		return nil
	}

	password := req.GetClickhouse().GetAdminPassword()

	err := impl.secrets.Put(ctx, domain.ClickhousePendingPasswordSecretRef(entityId), password)
	if err != nil {
		return rerrors.Wrap(err, "error storing pending clickhouse admin password")
	}

	payload.ClickhousePendingSecretOwner = entityId

	return nil
}

func (impl *Impl) dropPendingClickhousePassword(ctx context.Context, owner string) {
	if owner == "" {
		return
	}

	_ = impl.secrets.Delete(ctx, domain.ClickhousePendingPasswordSecretRef(owner))
}

func (impl *Impl) putPendingClickhouseAndCouchdbSecrets(
	ctx context.Context, payload *velez_api.RegisterContainerTaskPayload, entityId string,
	req *velez_api.RegisterContainer_Request,
) error {
	err := impl.putPendingCouchdbPassword(ctx, req)
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = impl.putPendingClickhousePassword(ctx, payload, entityId, req)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}
