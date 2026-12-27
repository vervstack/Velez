package dindsupport

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"time"

	"go.redsock.ru/rerrors"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

type secretValue struct {
	ref   domain.SecretRef
	value *string
}

func pkiValues(name string, p *PKI) []secretValue {
	return []secretValue{
		{domain.DindCACertSecretRef(name), &p.CACertPEM},
		{domain.DindCAKeySecretRef(name), &p.CAKeyPEM},
		{domain.DindServerCertSecretRef(name), &p.ServerCertPEM},
		{domain.DindServerKeySecretRef(name), &p.ServerKeyPEM},
		{domain.DindClientCertSecretRef(name), &p.ClientCertPEM},
		{domain.DindClientKeySecretRef(name), &p.ClientKeyPEM},
	}
}

//nolint:nilerr // Invalid partial writes are treated as an incomplete bundle.
func ReadPKI(ctx context.Context, store secrets.Store, name string) (*PKI, bool, error) {
	p := &PKI{}
	found := true

	for _, item := range pkiValues(name, p) {
		value, err := store.Get(ctx, item.ref)
		if err != nil {
			if rerrors.Is(err, user_errors.ErrSecretNotFound) {
				found = false

				continue
			}

			return nil, false, rerrors.Wrap(err)
		}

		*item.value = value
	}

	if !found {
		return nil, false, nil
	}

	server, serverErr := tls.X509KeyPair([]byte(p.ServerCertPEM), []byte(p.ServerKeyPEM))
	client, clientErr := tls.X509KeyPair([]byte(p.ClientCertPEM), []byte(p.ClientKeyPEM))
	ca, caErr := tls.X509KeyPair([]byte(p.CACertPEM), []byte(p.CAKeyPEM))

	if serverErr != nil || clientErr != nil || caErr != nil {
		return nil, false, nil
	}

	caCert, caErr := x509.ParseCertificate(ca.Certificate[0])
	if caErr != nil {
		return nil, false, nil
	}

	serverCert, serverErr := x509.ParseCertificate(server.Certificate[0])
	clientCert, clientErr := x509.ParseCertificate(client.Certificate[0])

	if serverErr != nil || clientErr != nil {
		return nil, false, nil
	}

	if serverCert.CheckSignatureFrom(caCert) != nil || clientCert.CheckSignatureFrom(caCert) != nil {
		return nil, false, nil
	}

	return p, true, nil
}
func PutOrLoadPKI(
	ctx context.Context, store secrets.Store, name string, extraNames []string, rotate bool,
) (*PKI, error) {
	if !rotate {
		p, found, err := ReadPKI(ctx, store, name)
		if err != nil {
			return nil, rerrors.Wrap(err)
		}

		if found {
			return p, nil
		}
	}

	p, err := GeneratePKI(name, extraNames, time.Now())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	for _, item := range pkiValues(name, p) {
		err = store.Put(ctx, item.ref, *item.value)
		if err != nil {
			return nil, rerrors.Wrap(err)
		}
	}

	return p, nil
}
