package environments

import (
	"context"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/storage"
)

// Resolve ignores the requested name and always returns the single default environment.
func Resolve(ctx context.Context, envStorage storage.EnvironmentsStorage, _ string) (domain.Environment, error) {
	if envStorage == nil {
		return domain.Environment{}, nil
	}

	env, err := envStorage.GetEnvironmentByName(ctx, DefaultEnvironmentName)
	if err != nil {
		return domain.Environment{}, rerrors.Wrap(err)
	}

	return env, nil
}
