package vcn

import (
	"context"
	"strconv"
	"strings"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service/user_errors"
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

func (s *Service) ListNetworkUsers(ctx context.Context, id string) ([]domain.VcnNamespace, error) {
	p, err := s.resolveBackend(ctx, id)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	users, err := p.ListNamespaces(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return users, nil
}

func (s *Service) CreateNetworkUser(ctx context.Context, id, name string) (domain.VcnNamespace, error) {
	if strings.TrimSpace(name) == "" {
		return domain.VcnNamespace{}, rerrors.Wrap(user_errors.ErrVcnUserNameRequired)
	}

	p, err := s.resolveBackend(ctx, id)
	if err != nil {
		return domain.VcnNamespace{}, rerrors.Wrap(err)
	}

	user, err := p.CreateNamespace(ctx, name)
	if err != nil {
		return domain.VcnNamespace{}, rerrors.Wrap(err)
	}

	return user, nil
}

func (s *Service) DeleteNetworkUser(ctx context.Context, id, userId string) error {
	namespaceId, err := strconv.ParseUint(userId, 10, 64)
	if err != nil || namespaceId == 0 {
		return rerrors.Wrap(user_errors.ErrVcnInvalidUserId)
	}

	p, err := s.resolveBackend(ctx, id)
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = p.DeleteNamespace(ctx, strconv.FormatUint(namespaceId, 10))
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}
