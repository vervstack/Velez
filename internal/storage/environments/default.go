package environments

import (
	"context"

	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/storage"
)

const (
	DefaultEnvironmentName = "PROD"
)

type defaultStorage struct {
	suffix string
}

// NewDefault returns the single-environment storage: only the default PROD
// environment exists and every name lookup resolves to it.
func NewDefault(suffix string) storage.EnvironmentsStorage {
	return &defaultStorage{suffix: suffix}
}

// NewStatic is kept for existing callers and ignores extra environment names.
func NewStatic(_ []string, defaultSuffix string) storage.EnvironmentsStorage {
	return NewDefault(defaultSuffix)
}

func (s *defaultStorage) GetEnvironmentByName(_ context.Context, _ string) (domain.Environment, error) {
	return domain.Environment{Id: 1, Name: DefaultEnvironmentName, Suffix: s.suffix}, nil
}
