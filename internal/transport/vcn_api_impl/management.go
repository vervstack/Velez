package vcn_api_impl

import (
	"context"
	"time"

	"github.com/rs/zerolog/log"
	"go.redsock.ru/rerrors"

	pb "go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
)

func (impl *Impl) ListVcnRoutes(ctx context.Context, req *pb.ListVcnRoutes_Request) (
	*pb.ListVcnRoutes_Response, error,
) {
	routes, err := impl.management.ListRoutes(ctx, req.GetNetworkId())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	resp := &pb.ListVcnRoutes_Response{Routes: make([]*pb.VcnRoute, 0, len(routes))}
	for _, route := range routes {
		routePb := &pb.VcnRoute{
			Id:         route.Id,
			Prefix:     route.Prefix,
			Advertised: route.IsAdvertised,
			Enabled:    route.IsEnabled,
			NodeId:     route.NodeId,
			NodeName:   route.NodeName,
		}

		resp.Routes = append(resp.Routes, routePb)
	}

	return resp, nil
}

func (impl *Impl) SetVcnRouteEnabled(ctx context.Context, req *pb.SetVcnRouteEnabled_Request) (
	*pb.SetVcnRouteEnabled_Response, error,
) {
	err := impl.management.SetRouteEnabled(ctx, req.GetNetworkId(), req.GetRouteId(), req.GetEnabled())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return &pb.SetVcnRouteEnabled_Response{}, nil
}

func (impl *Impl) DeleteVcnRoute(ctx context.Context, req *pb.DeleteVcnRoute_Request) (
	*pb.DeleteVcnRoute_Response, error,
) {
	err := impl.management.DeleteRoute(ctx, req.GetNetworkId(), req.GetRouteId())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return &pb.DeleteVcnRoute_Response{}, nil
}

func (impl *Impl) ListVcnPreauthKeys(ctx context.Context, req *pb.ListVcnPreauthKeys_Request) (
	*pb.ListVcnPreauthKeys_Response, error,
) {
	keys, err := impl.management.ListPreauthKeys(ctx, req.GetNetworkId(), req.GetNamespaceId())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	resp := &pb.ListVcnPreauthKeys_Response{Keys: make([]*pb.VcnPreauthKey, 0, len(keys))}
	for _, key := range keys {
		resp.Keys = append(resp.Keys, toPreauthKey(key))
	}

	return resp, nil
}

func (impl *Impl) CreateVcnPreauthKey(ctx context.Context, req *pb.CreateVcnPreauthKey_Request) (
	*pb.CreateVcnPreauthKey_Response, error,
) {
	keyReq := domain.CreatePreauthKeyReq{
		NamespaceId: req.GetNamespaceId(),
		IsReusable:  req.GetReusable(),
		IsEphemeral: req.GetEphemeral(),
	}

	if req != nil && req.ExpirationSeconds != nil {
		expiration := time.Now().UTC().Add(time.Duration(req.GetExpirationSeconds()) * time.Second)

		keyReq.Expiration = &expiration
	}

	key, err := impl.management.CreatePreauthKey(ctx, req.GetNetworkId(), keyReq)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return &pb.CreateVcnPreauthKey_Response{Key: toPreauthKey(key)}, nil
}

func (impl *Impl) ExpireVcnPreauthKey(ctx context.Context, req *pb.ExpireVcnPreauthKey_Request) (
	*pb.ExpireVcnPreauthKey_Response, error,
) {
	err := impl.management.ExpirePreauthKey(ctx, req.GetNetworkId(), req.GetNamespaceId(), req.GetKey())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return &pb.ExpireVcnPreauthKey_Response{}, nil
}

func (impl *Impl) RemoveVcnPeer(ctx context.Context, req *pb.RemoveVcnPeer_Request) (
	*pb.RemoveVcnPeer_Response, error,
) {
	err := impl.management.RemovePeer(ctx, req.GetNetworkId(), req.GetPeerId())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return &pb.RemoveVcnPeer_Response{}, nil
}

func (impl *Impl) ListVcnNetworkUsers(ctx context.Context, req *pb.ListVcnNetworkUsers_Request) (
	*pb.ListVcnNetworkUsers_Response, error,
) {
	users, err := impl.management.ListNetworkUsers(ctx, req.GetNetworkId())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	nodes, err := impl.networks.Peers(ctx, req.GetNetworkId())
	if err != nil {
		log.Error().Err(err).Msg("error listing network peers for detailed users")

		nodes = nil
	}

	return networkUsersResponse(users, nodes), nil
}

func networkUsersResponse(users []domain.VcnNamespace, nodes []domain.VcnNode) *pb.ListVcnNetworkUsers_Response {
	nodesByUser := make(map[string][]domain.VcnNode)

	for _, node := range nodes {
		if node.UserId != "" {
			nodesByUser[node.UserId] = append(nodesByUser[node.UserId], node)
		}
	}

	resp := &pb.ListVcnNetworkUsers_Response{
		Users:         make([]*pb.Namespace, 0, len(users)),
		DetailedUsers: make([]*pb.VcnNetworkUser, 0, len(users)),
	}
	for _, user := range users {
		namespace := namespaceToPb(user)
		detailedUser := &pb.VcnNetworkUser{User: namespace, Nodes: toPeers(nodesByUser[user.Id])}

		resp.Users = append(resp.Users, namespace)
		resp.DetailedUsers = append(resp.DetailedUsers, detailedUser)
	}

	return resp
}

func (impl *Impl) CreateVcnNetworkUser(ctx context.Context, req *pb.CreateVcnNetworkUser_Request) (
	*pb.CreateVcnNetworkUser_Response, error,
) {
	user, err := impl.management.CreateNetworkUser(ctx, req.GetNetworkId(), req.GetName())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return &pb.CreateVcnNetworkUser_Response{User: namespaceToPb(user)}, nil
}

func (impl *Impl) DeleteVcnNetworkUser(ctx context.Context, req *pb.DeleteVcnNetworkUser_Request) (
	*pb.DeleteVcnNetworkUser_Response, error,
) {
	err := impl.management.DeleteNetworkUser(ctx, req.GetNetworkId(), req.GetUserId())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return &pb.DeleteVcnNetworkUser_Response{}, nil
}

func toPreauthKey(key domain.VcnPreauthKey) *pb.VcnPreauthKey {
	return &pb.VcnPreauthKey{
		Id:            key.Id,
		Key:           key.Key,
		NamespaceId:   key.NamespaceId,
		NamespaceName: key.Namespace,
		Reusable:      key.IsReusable,
		Ephemeral:     key.IsEphemeral,
		Used:          key.IsUsed,
		CreatedAt:     toTimestamp(key.CreatedAt),
		Expiration:    toTimestamp(key.Expiration),
	}
}
