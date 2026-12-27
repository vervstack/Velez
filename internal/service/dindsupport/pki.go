package dindsupport

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"math/big"
	"net"
	"slices"
	"strings"
	"time"

	"go.redsock.ru/rerrors"
)

const (
	dindLocalhost  = "localhost"
	dindKeyBits    = 2048
	dindSerialBits = 128
	dindCAYears    = 5
	dindLeafYears  = 2
)

var errInvalidDindCertPEM = rerrors.New("invalid DinD certificate PEM")

type PKI struct {
	CACertPEM, CAKeyPEM, ServerCertPEM, ServerKeyPEM, ClientCertPEM, ClientKeyPEM string
}

func GeneratePKI(name string, extraNames []string, now time.Time) (*PKI, error) {
	caKey, err := rsa.GenerateKey(rand.Reader, dindKeyBits)
	if err != nil {
		return nil, rerrors.Wrap(err, "generate CA key")
	}

	caSerial, err := dindSerial()
	if err != nil {
		return nil, rerrors.Wrap(err, "generate CA serial")
	}

	ca := &x509.Certificate{
		SerialNumber: caSerial, Subject: pkix.Name{CommonName: "velez-dind-" + name + "-ca"},
		NotBefore: now.Add(-5 * time.Minute), NotAfter: now.AddDate(dindCAYears, 0, 0),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}

	caDER, err := x509.CreateCertificate(rand.Reader, ca, ca, &caKey.PublicKey, caKey)
	if err != nil {
		return nil, rerrors.Wrap(err, "create CA certificate")
	}

	dnsNames := []string{name, dindLocalhost}
	ips := []net.IP{net.ParseIP("127.0.0.1")}

	for _, entry := range extraNames {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}

		ip := net.ParseIP(entry)
		if ip == nil {
			if !slices.Contains(dnsNames, entry) {
				dnsNames = append(dnsNames, entry)
			}

			continue
		}

		if !slices.ContainsFunc(ips, ip.Equal) {
			ips = append(ips, ip)
		}
	}

	// Deduplicate the built-in DNS names as well.
	if name == dindLocalhost {
		dnsNames = dnsNames[1:]
	}

	server := &x509.Certificate{Subject: pkix.Name{CommonName: name}, DNSNames: dnsNames, IPAddresses: ips,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	client := &x509.Certificate{Subject: pkix.Name{CommonName: "velez-dind-" + name + "-client"},
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}

	serverCert, serverKey, err := dindLeaf(ca, caKey, server, now)
	if err != nil {
		return nil, rerrors.Wrap(err, "create server certificate")
	}

	clientCert, clientKey, err := dindLeaf(ca, caKey, client, now)
	if err != nil {
		return nil, rerrors.Wrap(err, "create client certificate")
	}

	result := &PKI{
		CACertPEM:     dindPEM("CERTIFICATE", caDER),
		CAKeyPEM:      dindPEM("RSA PRIVATE KEY", x509.MarshalPKCS1PrivateKey(caKey)),
		ServerCertPEM: serverCert, ServerKeyPEM: serverKey, ClientCertPEM: clientCert, ClientKeyPEM: clientKey,
	}

	return result, nil
}

func dindSerial() (*big.Int, error) {
	limit := new(big.Int).Lsh(big.NewInt(1), dindSerialBits)

	serial, err := rand.Int(rand.Reader, limit)
	if err != nil {
		return nil, rerrors.Wrap(err, "generate certificate serial")
	}

	return serial.Add(serial, big.NewInt(1)), nil
}

func dindLeaf(
	ca *x509.Certificate, caKey *rsa.PrivateKey, cert *x509.Certificate, now time.Time,
) (string, string, error) {
	key, err := rsa.GenerateKey(rand.Reader, dindKeyBits)
	if err != nil {
		return "", "", rerrors.Wrap(err, "generate key")
	}

	cert.SerialNumber, err = dindSerial()
	if err != nil {
		return "", "", rerrors.Wrap(err, "generate serial")
	}

	cert.NotBefore = now.Add(-5 * time.Minute)
	cert.NotAfter = now.AddDate(dindLeafYears, 0, 0)
	cert.KeyUsage = x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment

	der, err := x509.CreateCertificate(rand.Reader, cert, ca, &key.PublicKey, caKey)
	if err != nil {
		return "", "", rerrors.Wrap(err, "sign certificate")
	}

	return dindPEM("CERTIFICATE", der), dindPEM("RSA PRIVATE KEY", x509.MarshalPKCS1PrivateKey(key)), nil
}

func dindPEM(kind string, data []byte) string {
	block := &pem.Block{Type: kind, Bytes: data}

	return string(pem.EncodeToMemory(block))
}

func parseDindCertPEM(certPEM string) (*x509.Certificate, error) {
	block, _ := pem.Decode([]byte(certPEM))
	if block == nil || block.Type != "CERTIFICATE" {
		return nil, rerrors.Wrap(errInvalidDindCertPEM)
	}

	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, rerrors.Wrap(err, "parse DinD certificate")
	}

	return cert, nil
}

func CertExpiry(certPEM string) (time.Time, error) {
	cert, err := parseDindCertPEM(certPEM)
	if err != nil {
		return time.Time{}, rerrors.Wrap(err)
	}

	return cert.NotAfter, nil
}

func CAFingerprint(caCertPEM string) (string, error) {
	cert, err := parseDindCertPEM(caCertPEM)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	hash := sha256.Sum256(cert.Raw)

	return hex.EncodeToString(hash[:]), nil
}
