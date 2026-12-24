package domain

import (
	"time"
)

const (
	// DmsSecretScope is the secrets.Store scope for DMS provider API tokens.
	DmsSecretScope = "dms"

	// DmsEngineCloudflare is the engine type key for Cloudflare DNS.
	DmsEngineCloudflare = "cloudflare"
)

// DmsTokenSecretRef returns the SecretRef for a DMS provider API token.
func DmsTokenSecretRef(instanceName, tokenID string) SecretRef {
	return SecretRef{
		Scope: DmsSecretScope,
		Owner: instanceName,
		Key:   tokenID,
	}
}

// DmsInstance represents a non-containerized DMS service instance.
type DmsInstance struct {
	Name        string    `json:"Name"`
	EngineType  string    `json:"EngineType"`
	ServiceKey  string    `json:"ServiceKey"`
	Environment string    `json:"Environment"`
	CreatedAt   time.Time `json:"CreatedAt"`
}

// DmsTokenMeta holds non-secret metadata for a stored DMS API token.
type DmsTokenMeta struct {
	ID            string    `json:"ID"`
	SecretRef     string    `json:"SecretRef"`
	MaskedPreview string    `json:"MaskedPreview"`
	Label         string    `json:"Label"`
	CreatedAt     time.Time `json:"CreatedAt"`
}

// DmsZone represents a DNS zone accessible to a DMS token.
type DmsZone struct {
	ID      string `json:"ID"`
	Name    string `json:"Name"`
	Account string `json:"Account"`
	TokenID string `json:"TokenID"`
}

// DnsRecord represents a DNS record in a zone.
type DnsRecord struct {
	ID      string
	ZoneID  string
	Type    string
	Name    string
	Content string
	TTL     uint32
	Proxied bool
}
