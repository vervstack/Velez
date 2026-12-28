package verv_services

import (
	"context"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/storage/environments"
)

func (v *VervServicesServiceImpl) GetEnvironment(ctx context.Context, name string) (domain.Environment, error) {
	env, err := environments.Resolve(ctx, v.dataStorage.Environments(), name)
	if err != nil {
		return domain.Environment{}, rerrors.Wrap(err)
	}

	return env, nil
}

func (v *VervServicesServiceImpl) ResolveEnvironmentSuffix(ctx context.Context, name string) (string, error) {
	env, err := v.GetEnvironment(ctx, name)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	return env.Suffix, nil
}
