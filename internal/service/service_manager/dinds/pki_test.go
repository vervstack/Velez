package dinds

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func Test_DindPKI_Certificates(t *testing.T) {
	t.Parallel()

	now := time.Now().UTC().Truncate(time.Second)
	names := []string{" example.test ", "192.0.2.1", "2001:db8::1", "192.0.2.1", dindLocalhost, ""}
	pki, err := generateDindPKI("engine", names, now)
	require.NoError(t, err)

	ca, err := parseDindCertPEM(pki.CACertPEM)
	require.NoError(t, err)

	server, err := parseDindCertPEM(pki.ServerCertPEM)
	require.NoError(t, err)

	client, err := parseDindCertPEM(pki.ClientCertPEM)
	require.NoError(t, err)
	require.NoError(t, server.CheckSignatureFrom(ca))
	require.NoError(t, client.CheckSignatureFrom(ca))
	require.Equal(t, []string{"engine", dindLocalhost, "example.test"}, server.DNSNames)
	require.Len(t, server.IPAddresses, 3)
	require.True(t, server.IPAddresses[0].Equal(net.ParseIP("127.0.0.1")))
	require.True(t, server.IPAddresses[1].Equal(net.ParseIP("192.0.2.1")))
	require.True(t, server.IPAddresses[2].Equal(net.ParseIP("2001:db8::1")))

	roots := x509.NewCertPool()
	roots.AddCert(ca)

	serverOptions := x509.VerifyOptions{
		Roots: roots, DNSName: "engine", CurrentTime: now,
		KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}

	_, err = server.Verify(serverOptions)
	require.NoError(t, err)

	clientOptions := x509.VerifyOptions{
		Roots: roots, CurrentTime: now, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}

	_, err = client.Verify(clientOptions)
	require.NoError(t, err)

	expiry, err := dindCertExpiry(pki.ServerCertPEM)
	require.NoError(t, err)
	require.True(t, expiry.Equal(now.AddDate(2, 0, 0)))

	fingerprint, err := dindCAFingerprint(pki.CACertPEM)
	require.NoError(t, err)

	sum := sha256.Sum256(ca.Raw)
	require.Equal(t, hex.EncodeToString(sum[:]), fingerprint)

	_, err = dindCertExpiry("garbage")
	require.Error(t, err)

	_, err = dindCAFingerprint("garbage")
	require.Error(t, err)
}
