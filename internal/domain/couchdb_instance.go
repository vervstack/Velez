package domain

import (
	"time"
)

const (
	// SecretScopeCouchdb holds the admin password for a provisioned CouchDB instance.
	SecretScopeCouchdb = "couchdb"
	// SecretScopeCouchdbOnboardingPending holds the temporary admin password
	// supplied during onboarding before the instance is registered.
	SecretScopeCouchdbOnboardingPending = "couchdb-onboarding-pending"
	// SecretKeyCouchdbAdminPassword is the secret key for the CouchDB admin password.
	SecretKeyCouchdbAdminPassword = "admin_password"
	// SecretScopeCouchdbReplicationSource holds a replication source password in
	// secrets.Store's non-container backend (never container env or in-memory cache).
	SecretScopeCouchdbReplicationSource = "couchdb-replication-source"
	// SecretKeyCouchdbReplicationSourcePassword is the key for that password.
	SecretKeyCouchdbReplicationSourcePassword = "source_password"
)

// CouchdbAdminPasswordSecretRef returns the SecretRef for a CouchDB instance's
// admin password. owner is the bare instance name (without the couchdb_ prefix).
func CouchdbAdminPasswordSecretRef(owner string) SecretRef {
	return SecretRef{
		Scope: SecretScopeCouchdb,
		Owner: owner,
		Key:   SecretKeyCouchdbAdminPassword,
	}
}

// CouchdbPendingPasswordSecretRef returns the temporary SecretRef used during
// CouchDB container onboarding.
func CouchdbPendingPasswordSecretRef(owner string) SecretRef {
	return SecretRef{
		Scope: SecretScopeCouchdbOnboardingPending,
		Owner: owner,
		Key:   SecretKeyCouchdbAdminPassword,
	}
}

// CouchdbReplicationSourcePasswordSecretRef returns the SecretRef for the source
// CouchDB password of a mirror whose target is bareName (without couchdb_ prefix).
func CouchdbReplicationSourcePasswordSecretRef(owner string) SecretRef {
	return SecretRef{
		Scope: SecretScopeCouchdbReplicationSource,
		Owner: owner,
		Key:   SecretKeyCouchdbReplicationSourcePassword,
	}
}

// CouchdbInstance represents a CouchDB-as-a-Service satellite record.
type CouchdbInstance struct {
	ServiceId     int64
	AdminUsername string
	SecretRef     string
	Port          int32
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// UpsertCouchdbInstanceReq is the input to CouchdbInstancesStorage.UpsertCouchdbInstance.
type UpsertCouchdbInstanceReq struct {
	ServiceId     int64
	AdminUsername string
	SecretRef     string
	Port          int32
}
