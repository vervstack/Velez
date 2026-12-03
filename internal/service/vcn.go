package service

import (
	"context"

	"go.vervstack.ru/Velez/internal/domain"
)

type VcnService interface {
	Create(ctx context.Context, req CreateVcnNetworkRequest) (domain.Network, error)
	List(ctx context.Context) ([]domain.Network, error)
	Get(ctx context.Context, id string) (VcnNetworkDetails, error)
	Drop(ctx context.Context, id string) error
	Peers(ctx context.Context, id string) ([]domain.VcnNode, error)
	IssueApiKey(ctx context.Context, id string) (string, error)
	ExpireApiKey(ctx context.Context, id, prefix string) error
	CurrentNode(ctx context.Context) (string, error)
}

type VcnManagementService interface {
	ListRoutes(ctx context.Context, id string) ([]domain.VcnRoute, error)
	SetRouteEnabled(ctx context.Context, id string, routeId string, enabled bool) error
	DeleteRoute(ctx context.Context, id string, routeId string) error
	ListPreauthKeys(ctx context.Context, id string, namespaceId string) ([]domain.VcnPreauthKey, error)
	CreatePreauthKey(ctx context.Context, id string, req domain.CreatePreauthKeyReq) (domain.VcnPreauthKey, error)
	ExpirePreauthKey(ctx context.Context, id string, namespaceId, key string) error
	RemovePeer(ctx context.Context, id string, peerId string) error
	ListNetworkUsers(ctx context.Context, id string) ([]domain.VcnNamespace, error)
	CreateNetworkUser(ctx context.Context, id, name string) (domain.VcnNamespace, error)
	DeleteNetworkUser(ctx context.Context, id, userId string) error
}

type CreateVcnNetworkRequest struct {
	Name string
	Host string

	Deploy   *domain.SetupHeadscaleRequest
	External *VcnExternalSource
	Onboard  *VcnOnboardSource
}

type VcnOnboardSource struct {
	ContainerId string
	Url         string
}

type VcnExternalSource struct {
	Url   string
	Token string
}

type VcnNetworkDetails struct {
	Network domain.Network
	Peers   []domain.VcnNode
	ApiKeys []domain.VcnApiKey
}
