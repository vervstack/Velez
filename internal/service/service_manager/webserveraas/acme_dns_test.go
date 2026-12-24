package webserveraas

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"go.vervstack.ru/Velez/internal/api/server/velez_api"
)

func TestAcmeDnsJob(t *testing.T) {
	req := &velez_api.EnableAcmeDnsCerts_Request{Name: "ws", Domains: []string{"example.com", "sub.example.com"},
		Email: "admin@example.com", DmsInstance: "dns", HookBaseUrl: "http://172.17.0.1:53890"}
	job := acmeDnsJob(req, "env", "nginx-container", "plaintext-secret")
	require.Equal(t, dnsDefaultSchedule, job.GetSchedule())
	require.Equal(t, "certbot/certbot", job.GetImage())
	require.Equal(t, []string{"/bin/sh", "-c"}, job.GetCommand()[:2])

	command := job.GetCommand()[2]
	for _, part := range []string{"--manual", "--preferred-challenges dns", "--cert-name 'example.com'",
		"-d 'example.com'", "-d 'sub.example.com'", "--manual-auth-hook", "--manual-cleanup-hook"} {
		require.Contains(t, command, part)
	}

	encoded := strings.SplitN(strings.TrimPrefix(command, "echo '"), "'", 2)[0]
	source, err := base64.StdEncoding.DecodeString(encoded)
	require.NoError(t, err)
	require.Contains(t, string(source), "VELEZ_DNS_HOOK_TOKEN_FILE")
	require.Contains(t, string(source), "CERTBOT_VALIDATION")
	require.Contains(t, string(source), "VELEZ_DNS_HOOK_URL")
	require.Contains(t, string(source), "VELEZ_DNS_PROPAGATION_SECONDS")
	require.Contains(t, string(source), "CERTBOT_DOMAIN")
	require.Len(t, job.GetVolumes(), 1)
	require.Equal(t, "conf", job.GetVolumes()[0].GetSubpath())
	require.Equal(t, acmeConf, job.GetVolumes()[0].GetContainerPath())
	require.False(t, job.GetVolumes()[0].GetIsReadOnly())

	for _, value := range job.GetEnv() {
		require.NotContains(t, value, "plaintext-secret")
	}

	require.NotContains(t, command, "plaintext-secret")
	require.Equal(t, []string{acmeNginx, "-s", acmeReload}, job.GetOnSuccess()[0].GetExec().GetCommand())
}
