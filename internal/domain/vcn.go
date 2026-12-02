package domain

import (
	"time"
)

type VcnNamespace struct {
	Id   string `json:"id"`
	Name string `json:"name"`
}

type ListVpnNamespaces struct {
	Id   *string `json:"id"`
	Name *string `json:"name"`
}

type ConnectServiceToVcn struct {
	ServiceName string `json:"service_name"`
}
type RegisterVcnNodeReq struct {
	Key      string `json:"key"`
	Username string `json:"username"`
}

type GetVcnAuthKeyReq struct {
	NamespaceId  string `json:"namespace_id"`
	ReusableOnly bool   `json:"reusable_only"`
}

type VcnAuthKey struct {
	Key string `json:"key"`
}

type VcnApiKey struct {
	Id         string
	Prefix     string
	Expiration time.Time
	CreatedAt  time.Time
	LastSeen   time.Time
}

type IssueClientKey struct {
	NamespaceId string `json:"namespace_id"`
	Reusable    bool   `json:"reusable"`
}

type SetupHeadscaleRequest struct {
	ExposeToPort *string `json:"expose_to_port"`
	CustomImage  *string `json:"custom_image"`
}

type SetupHeadscaleResponse struct {
	Token string `json:"token"`
}

type VcnRoute struct {
	Id           string
	Prefix       string
	IsAdvertised bool
	IsEnabled    bool
	NodeId       string
	NodeName     string
}

type VcnPreauthKey struct {
	Id          string
	Key         string
	NamespaceId string
	Namespace   string
	IsReusable  bool
	IsEphemeral bool
	IsUsed      bool
	CreatedAt   time.Time
	Expiration  time.Time
}

type CreatePreauthKeyReq struct {
	NamespaceId string
	IsReusable  bool
	IsEphemeral bool
	Expiration  *time.Time
}
