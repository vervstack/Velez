package webserveraas

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/url"
	"strconv"
	"strings"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"github.com/google/uuid"
	"go.redsock.ru/rerrors"
	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service/service_manager/cronjobs"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

const (
	dnsTokenFile       = "/etc/letsencrypt/.velez-dns01-hook-token"
	dnsDefaultSchedule = "17 3 * * *"
	dnsConfSubpath     = "conf"
	dnsWwwSubpath      = "www"
	dnsTokenBytes      = 32
	dnsTokenMode       = 0o600
	dnsHookScript      = `import json, os, sys, time, urllib.request, urllib.error
url = os.environ['VELEZ_DNS_HOOK_URL']
with open(os.environ['VELEZ_DNS_HOOK_TOKEN_FILE'], encoding='utf-8') as f:
    token = f.read().strip()
data = json.dumps({'action': sys.argv[1], 'domain': os.environ['CERTBOT_DOMAIN'],
                   'validation': os.environ['CERTBOT_VALIDATION']}).encode()
request = urllib.request.Request(url, data=data, headers={'Content-Type': 'application/json',
    'Authorization': 'Bearer ' + token}, method='POST')
for attempt in range(2):
    try:
        with urllib.request.urlopen(request, timeout=30) as response:
            if response.status // 100 != 2:
                raise RuntimeError('hook returned HTTP ' + str(response.status))
        break
    except urllib.error.HTTPError as error:
        body = error.read(4096).decode('utf-8', 'replace')
        body = body.replace(token, '[redacted]').replace(os.environ['CERTBOT_VALIDATION'], '[redacted]')
        print('hook returned HTTP ' + str(error.code) + ': ' + body, file=sys.stderr)
        sys.exit(1)
    except (urllib.error.URLError, TimeoutError) as error:
        if attempt:
            print('hook network error', file=sys.stderr)
            sys.exit(1)
        time.sleep(1)
if sys.argv[1] == 'present':
    time.sleep(int(os.environ.get('VELEZ_DNS_PROPAGATION_SECONDS', '30')))
`
)

type DnsInstanceLookup interface {
	GetInstance(ctx context.Context, name string) (domain.DmsInstance, error)
}

func (s *Service) SetDnsInstanceLookup(d DnsInstanceLookup) { s.dnsInstances = d }

func (s *Service) validateAcmeDns(ctx context.Context, req *velez_api.EnableAcmeDnsCerts_Request) error {
	base := &velez_api.EnableAcmeCerts_Request{Name: req.GetName(), Domains: req.GetDomains(), Email: req.GetEmail()}

	err := validateAcme(base)
	if err != nil {
		return rerrors.Wrap(err)
	}

	if req.GetDmsInstance() == "" || s.dnsInstances == nil {
		return rerrors.Wrap(user_errors.New("DMS instance is required"))
	}

	_, err = s.dnsInstances.GetInstance(ctx, req.GetDmsInstance())
	if err != nil {
		return rerrors.Wrap(err)
	}

	u, err := url.Parse(req.GetHookBaseUrl())
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil ||
		u.RawQuery != "" || u.Fragment != "" {
		return rerrors.Wrap(user_errors.New("invalid hook base URL"))
	}

	if req.PropagationSeconds != nil && (req.GetPropagationSeconds() < 1 || req.GetPropagationSeconds() > 600) {
		return rerrors.Wrap(user_errors.New("propagation seconds must be between 1 and 600"))
	}

	schedule := req.GetSchedule()
	if schedule == "" {
		schedule = dnsDefaultSchedule
	}

	_, err = cronjobs.ParseSchedule(schedule)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func acmeDnsJob(
	req *velez_api.EnableAcmeDnsCerts_Request, environment, containerName, token string,
) *velez_api.CronJob {
	seconds := req.GetPropagationSeconds()
	if seconds == 0 {
		seconds = 30
	}

	schedule := req.GetSchedule()
	if schedule == "" {
		schedule = dnsDefaultSchedule
	}

	domains := make([]string, len(req.GetDomains()))
	allowed := make([]string, len(req.GetDomains()))

	for i, d := range req.GetDomains() {
		domains[i] = strings.TrimSuffix(d, ".")
		allowed[i] = strings.ToLower(domains[i])
	}

	hash := sha256.Sum256([]byte(token))
	args := []string{"exec certbot certonly --manual --preferred-challenges dns --non-interactive --agree-tos",
		"--keep-until-expiring --email \"$ACME_EMAIL\" --cert-name '" + domains[0] + "'"}

	if req.GetServer() != "" {
		args = append(args, "--server \"$ACME_SERVER\" --no-verify-ssl")
	}

	for _, d := range domains {
		args = append(args, "-d '"+d+"'")
	}

	args = append(args, "--manual-auth-hook 'python3 /tmp/dns01_hook.py present'",
		"--manual-cleanup-hook 'python3 /tmp/dns01_hook.py cleanup'")

	script := "echo '" + base64.StdEncoding.EncodeToString([]byte(dnsHookScript)) +
		"' | base64 -d > /tmp/dns01_hook.py && " + strings.Join(args, " ")
	conf := dnsConfSubpath
	volume := &velez_api.Volume{VolumeName: req.GetName() + "-acme", ContainerPath: acmeConf, Subpath: &conf}
	execHook := &velez_api.CronExec{ContainerName: containerName, Command: []string{acmeNginx, "-s", acmeReload}}
	hook := &velez_api.CronHook{Exec: execHook}

	return &velez_api.CronJob{Name: req.GetName() + "-acme", ServiceName: req.GetName(), Environment: environment,
		Schedule: schedule, Image: "certbot/certbot", Command: []string{"/bin/sh", "-c", script},
		Volumes: []*velez_api.Volume{volume}, OnSuccess: []*velez_api.CronHook{hook}, Env: map[string]string{
			"ACME_EMAIL": req.GetEmail(), "ACME_SERVER": req.GetServer(),
			"VELEZ_DNS_HOOK_ENABLED": "1", "VELEZ_DNS_HOOK_TOKEN_SHA256": hex.EncodeToString(hash[:]),
			"VELEZ_DNS_ALLOWED_DOMAINS": strings.Join(allowed, ","), "VELEZ_DNS_DMS_INSTANCE": req.GetDmsInstance(),
			"VELEZ_DNS_HOOK_URL":        strings.TrimRight(req.GetHookBaseUrl(), "/") + "/api/webserver/acme/dns-hook",
			"VELEZ_DNS_HOOK_TOKEN_FILE": dnsTokenFile, "VELEZ_DNS_PROPAGATION_SECONDS": strconv.Itoa(int(seconds)),
		}}
}

func writeAcmeDnsToken(
	ctx context.Context, runtime container_runtime.ContainerRuntime, volumeName string,
) (string, error) {
	raw := make([]byte, dnsTokenBytes)

	_, err := rand.Read(raw)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	token := hex.EncodeToString(raw)
	id := uuid.NewString()
	marker := "/acme/.dns-ready-" + id
	cfg := &container.Config{Image: "alpine", Cmd: []string{"sh", "-c", "while [ ! -f " + marker +
		" ]; do sleep 1; done; rm -f " + marker}}
	host := &container.HostConfig{Mounts: []mount.Mount{{Type: mount.TypeVolume, Source: volumeName, Target: "/acme"}}}
	create := container_runtime.ContainerCreateRequest{Config: &container_runtime.ContainerConfig{Config: cfg},
		HostConfig: &container_runtime.HostConfig{HostConfig: host}, ContainerName: "acme-token-" + id}

	created, err := runtime.ContainerCreate(ctx, create)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	defer func() { _ = runtime.Remove(context.WithoutCancel(ctx), created.ID) }()

	err = runtime.Start(ctx, created.ID)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	err = runtime.CopyToContainer(ctx, created.ID, "/acme/conf/.velez-dns01-hook-token", []byte(token), dnsTokenMode)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	err = runtime.CopyToContainer(ctx, created.ID, marker, []byte("ready"), dnsTokenMode)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	waiter, ok := runtime.(interface {
		Wait(ctx context.Context, id string) (int32, error)
	})
	if !ok {
		return "", rerrors.Wrap(user_errors.New("container runtime cannot wait for ACME token initialization"))
	}

	status, err := waiter.Wait(ctx, created.ID)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	if status != 0 {
		return "", rerrors.Wrap(user_errors.New("ACME token initialization failed"))
	}

	return token, nil
}
