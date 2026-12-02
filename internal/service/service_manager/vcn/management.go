package vcn

import (
	"context"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/domain"
)

func (s *Service) ListRoutes(ctx context.Context, id string) ([]domain.VcnRoute, error) {
	p, err := s.resolveBackend(ctx, id)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	result, err := p.ListRoutes(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return result, nil
}

func (s *Service) SetRouteEnabled(ctx context.Context, id string, routeId string, enabled bool) error {
	p, err := s.resolveBackend(ctx, id)
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = p.SetRouteEnabled(ctx, routeId, enabled)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func (s *Service) DeleteRoute(ctx context.Context, id string, routeId string) error {
	p, err := s.resolveBackend(ctx, id)
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = p.DeleteRoute(ctx, routeId)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func (s *Service) ListPreauthKeys(ctx context.Context, id string, namespaceId string) ([]domain.VcnPreauthKey, error) {
	p, err := s.resolveBackend(ctx, id)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	result, err := p.ListPreauthKeys(ctx, namespaceId)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return result, nil
}

func (s *Service) CreatePreauthKey(
	ctx context.Context, id string, req domain.CreatePreauthKeyReq,
) (domain.VcnPreauthKey, error) {
	p, err := s.resolveBackend(ctx, id)
	if err != nil {
		return domain.VcnPreauthKey{}, rerrors.Wrap(err)
	}

	result, err := p.CreatePreauthKey(ctx, req)
	if err != nil {
		return domain.VcnPreauthKey{}, rerrors.Wrap(err)
	}

	return result, nil
}

func (s *Service) ExpirePreauthKey(ctx context.Context, id string, namespaceId, key string) error {
	p, err := s.resolveBackend(ctx, id)
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = p.ExpirePreauthKey(ctx, namespaceId, key)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func (s *Service) RemovePeer(ctx context.Context, id string, peerId string) error {
	p, err := s.resolveBackend(ctx, id)
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = p.RemoveNode(ctx, peerId)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}
