package domain

import (
	"time"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
)

// DindInstance is the dind-specific satellite row (velez.dind_instances) for a
// Docker-in-Docker service.
type DindInstance struct {
	ServiceId       int64
	IsSysboxEnabled bool
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type UpsertDindInstanceReq struct {
	ServiceId       int64
	IsSysboxEnabled bool
}

type CreateDindReq struct {
	ExposeSocket    bool
	SocketHostPort  uint32
	PortRanges      []*velez_api.DindPortRange
	Name            string
	Environment     string
	IsSysboxEnabled bool
}

type DindView struct {
	DindInstance

	Name                     string
	Address                  string
	SocketExposed            bool
	SocketHostPort           uint32
	PortRanges               []*velez_api.DindPortRange
	HasCertificate           bool
	CertificateExpiresAt     *time.Time
	CertificateCAFingerprint string
}

type DindCertificateView struct {
	HasCertificate bool
	SocketExposed  bool
	SocketHostPort uint32
	ExpiresAt      *time.Time
	CAFingerprint  string
	CAPem          string
}
type DindClientBundle struct {
	CAPem      string
	CertPem    string
	KeyPem     string
	DockerHost string
}
