package webserveraas

import (
	"testing"

	"github.com/stretchr/testify/require"
	"go.vervstack.ru/Velez/internal/api/server/velez_api"
)

const (
	testAcmeEmail     = "admin@example.com"
	testAcmeDomain    = "example.com"
	testAcmeWwwDomain = "www.example.com"
)

func TestValidateAcme(t *testing.T) {
	tests := []struct {
		name    string
		domains []string
		email   string
		valid   bool
	}{
		{name: "valid", domains: []string{testAcmeDomain, testAcmeWwwDomain}, email: testAcmeEmail, valid: true},
		{name: "empty domains", email: testAcmeEmail},
		{name: "invalid hostname", domains: []string{"-bad.example.com"}, email: testAcmeEmail},
		{name: "wildcard", domains: []string{"*.example.com"}, email: testAcmeEmail},
		{name: "empty email", domains: []string{testAcmeDomain}},
		{name: "display email", domains: []string{testAcmeDomain}, email: "Admin <admin@example.com>"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := &velez_api.EnableAcmeCerts_Request{Name: "test", Domains: tc.domains, Email: tc.email}
			err := validateAcme(req)

			if tc.valid {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
			}
		})
	}
}

func TestAcmeJob(t *testing.T) {
	req := &velez_api.EnableAcmeCerts_Request{
		Name: "server", Domains: []string{testAcmeDomain, testAcmeWwwDomain}, Email: testAcmeEmail,
	}
	job := acmeJob(req, "prod", "web-prod")
	require.Equal(t, "server-acme", job.GetName())
	require.Equal(t, "server", job.GetServiceName())
	require.Equal(t, "prod", job.GetEnvironment())
	require.Equal(t, "17 3 * * *", job.GetSchedule())
	require.Equal(t, []string{
		"certonly", "--webroot", "--webroot-path", acmeWebroot, "--email", testAcmeEmail,
		"--agree-tos", "--no-eff-email", "--keep-until-expiring", "-d", testAcmeDomain, "-d", testAcmeWwwDomain,
	}, job.GetCommand())
	require.Equal(t, "web-prod", job.GetOnSuccess()[0].GetExec().GetContainerName())
	require.Equal(t, "server-acme", acmeJob(req, "prod", "web-prod").GetName())
}

func TestAcmeJobServerOverride(t *testing.T) {
	req := &velez_api.EnableAcmeCerts_Request{
		Name: testAcmeDomain, Domains: []string{testAcmeDomain}, Email: testAcmeEmail,
		Server: "https://172.17.0.1:14000/dir",
	}
	job := acmeJob(req, "prod", "web-prod")

	require.Equal(t, []string{
		"certonly", "--webroot", "--webroot-path", acmeWebroot, "--email", testAcmeEmail,
		"--agree-tos", "--no-eff-email", "--keep-until-expiring",
		"--server", "https://172.17.0.1:14000/dir", "--no-verify-ssl",
		"-d", testAcmeDomain,
	}, job.GetCommand())
}
