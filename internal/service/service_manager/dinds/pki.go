package dinds

import (
	"crypto/x509"
	"encoding/pem"
	"time"

	"go.redsock.ru/rerrors"
	"go.vervstack.ru/Velez/internal/service/dindsupport"
)

const (
	dindLocalhost = "localhost"
)

type dindPKI = dindsupport.PKI

var errInvalidDindCertPEM = rerrors.New("invalid DinD certificate PEM")

func generateDindPKI(name string, names []string, now time.Time) (*dindPKI, error) {
	p, err := dindsupport.GeneratePKI(name, names, now)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return p, nil
}
func dindCertExpiry(pem string) (time.Time, error) {
	expiry, err := dindsupport.CertExpiry(pem)
	if err != nil {
		return time.Time{}, rerrors.Wrap(err)
	}

	return expiry, nil
}
func dindCAFingerprint(pem string) (string, error) {
	fingerprint, err := dindsupport.CAFingerprint(pem)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	return fingerprint, nil
}
func parseDindCertPEM(value string) (*x509.Certificate, error) {
	block, _ := pem.Decode([]byte(value))
	if block == nil {
		return nil, rerrors.Wrap(errInvalidDindCertPEM)
	}

	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return cert, nil
}
