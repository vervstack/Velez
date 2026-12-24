package app

import (
	"context"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/clients/cluster_clients"
)

type dmsMetadataStorage struct {
	state cluster_clients.ClusterStateManagerContainer
}

func (s *dmsMetadataStorage) Get(ctx context.Context, name string) (map[string][]byte, error) {
	files, err := s.state.Vervonomicons().Get(ctx, name)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return files, nil
}

func (s *dmsMetadataStorage) Put(ctx context.Context, name string, files map[string][]byte) error {
	err := s.state.Vervonomicons().Put(ctx, name, files)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func (s *dmsMetadataStorage) CompareAndSet(
	ctx context.Context,
	name string,
	expected, replacement map[string][]byte,
) (bool, error) {
	updated, err := s.state.Vervonomicons().CompareAndSet(ctx, name, expected, replacement)
	if err != nil {
		return false, rerrors.Wrap(err)
	}

	return updated, nil
}

type dmsInventory struct {
	state cluster_clients.ClusterStateManagerContainer
}

func (s *dmsInventory) UpsertService(ctx context.Context, name, displayName string) error {
	err := s.state.Services().UpsertService(ctx, name, displayName)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func (s *dmsInventory) Delete(ctx context.Context, name string) error {
	err := s.state.Services().Delete(ctx, name)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}
