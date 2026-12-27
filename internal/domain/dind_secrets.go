package domain

const (
	// DindSecretScope identifies DinD PKI secrets.
	DindSecretScope         = "dind"
	dindCACertSecretKey     = "ca_cert"
	dindCAKeySecretKey      = "ca_key"
	dindServerCertSecretKey = "server_cert"
	dindServerKeySecretKey  = "server_key"
	dindClientCertSecretKey = "client_cert"
	dindClientKeySecretKey  = "client_key"
)

// DindCACertSecretRef identifies the DinD ca cert secret.
func DindCACertSecretRef(name string) SecretRef {
	return SecretRef{Scope: DindSecretScope, Owner: name, Key: dindCACertSecretKey}
}

// DindCAKeySecretRef identifies the DinD ca key secret.
func DindCAKeySecretRef(name string) SecretRef {
	return SecretRef{Scope: DindSecretScope, Owner: name, Key: dindCAKeySecretKey}
}

// DindServerCertSecretRef identifies the DinD server cert secret.
func DindServerCertSecretRef(name string) SecretRef {
	return SecretRef{Scope: DindSecretScope, Owner: name, Key: dindServerCertSecretKey}
}

// DindServerKeySecretRef identifies the DinD server key secret.
func DindServerKeySecretRef(name string) SecretRef {
	return SecretRef{Scope: DindSecretScope, Owner: name, Key: dindServerKeySecretKey}
}

// DindClientCertSecretRef identifies the DinD client cert secret.
func DindClientCertSecretRef(name string) SecretRef {
	return SecretRef{Scope: DindSecretScope, Owner: name, Key: dindClientCertSecretKey}
}

// DindClientKeySecretRef identifies the DinD client key secret.
func DindClientKeySecretRef(name string) SecretRef {
	return SecretRef{Scope: DindSecretScope, Owner: name, Key: dindClientKeySecretKey}
}
