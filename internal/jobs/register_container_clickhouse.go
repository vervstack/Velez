package jobs

import (
	"context"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/rs/zerolog/log"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/clickhouse"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/clients/node_clients/docker/dockerutils/parser"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

const (
	loopbackClickhouseHost       = "127.0.0.1"
	clickhouseOnboardStagingPath = "/tmp/velez-clickhouse-onboard.xml"
	clickhouseOnboardNextPath    = domain.ClickhouseConfigDir + "/velez.onboard-next"
)

type verifyClickhouseOnboardJob struct {
	runtimes container_runtime.RuntimeResolver
	secrets  secrets.Store
	payload  *velez_api.RegisterContainerTaskPayload
}

func (j *verifyClickhouseOnboardJob) Do(ctx context.Context) error {
	info, err := inspectRegisteredContainer(ctx, j.runtimes, j.payload)
	if err != nil {
		return rerrors.Wrap(err)
	}

	rt, err := j.runtimes.Runtime(ctx, j.payload.GetEnvironment())
	if err != nil {
		return rerrors.Wrap(err, "error resolving runtime for clickhouse onboard verify")
	}

	envMap := parser.ToDockerEnv(info.Config.Env)

	pendingPassword, err := readPendingClickhouseOnboardPassword(
		ctx, j.secrets, j.payload.GetClickhousePendingSecretOwner(),
	)
	if err != nil {
		return rerrors.Wrap(err)
	}

	login, err := verifyClickhouseOnboardCredentials(
		ctx, rt, info.ID, envMap, j.payload.GetClickhouseAdminUsername(), pendingPassword,
	)
	if err != nil {
		return rerrors.Wrap(err)
	}

	_, serviceName, err := domain.NormalizeClickhouseName(j.payload.GetServiceName())
	if err != nil {
		return rerrors.Wrap(err)
	}

	bare := strings.TrimPrefix(serviceName, labels.ClickhouseNamePrefix)

	err = j.secrets.Put(ctx, domain.ClickhouseAdminPasswordSecretRef(bare), login.Password)
	if err != nil {
		return rerrors.Wrap(err, "store final clickhouse onboard admin password")
	}

	j.payload.ClickhouseAdminUsername = login.Username
	j.payload.ServiceName = serviceName

	err = deletePendingClickhouseOnboardSecret(ctx, j.secrets, j.payload.GetClickhousePendingSecretOwner())
	if err != nil {
		log.Ctx(ctx).Warn().Err(err).Msg("error deleting pending clickhouse onboard secret")
	}

	return nil
}

func readPendingClickhouseOnboardPassword(ctx context.Context, store secrets.Store, owner string) (string, error) {
	if owner == "" {
		return "", nil
	}

	value, err := store.Get(ctx, domain.ClickhousePendingPasswordSecretRef(owner))
	if err != nil {
		if rerrors.Is(err, user_errors.ErrSecretNotFound) {
			return "", nil
		}

		return "", rerrors.Wrap(err, "read pending clickhouse onboard password")
	}

	return value, nil
}

func deletePendingClickhouseOnboardSecret(ctx context.Context, store secrets.Store, owner string) error {
	if owner == "" {
		return nil
	}

	err := store.Delete(ctx, domain.ClickhousePendingPasswordSecretRef(owner))
	if err != nil && !rerrors.Is(err, user_errors.ErrSecretNotFound) {
		return rerrors.Wrap(err)
	}

	return nil
}

// verifyClickhouseOnboardCredentials verifies admin credentials via clickhouse-client exec in the candidate.
// A verified passwordless account gets a generated password enforced on recreate.
func verifyClickhouseOnboardCredentials(
	ctx context.Context, rt container_runtime.ContainerRuntime, containerID string,
	containerEnv map[string]string, requestUser, pendingPassword string,
) (clickhouseOnboardLogin, error) {
	user := strings.TrimSpace(containerEnv[domain.ClickhouseEnvUser])
	if user == "" {
		user = clickhouseAdminUserFromEnvValue(requestUser)
	}

	password := pendingPassword
	if password == "" {
		password = containerEnv[domain.ClickhouseEnvPassword]
	}

	candidate := clickhouseOnboardLogin{Username: user, Password: password}
	client := clickhouse.NewInspectedExecClient(rt, containerID, candidate.Username, candidate.Password)

	err := client.Ping(ctx)
	if err == nil {
		if candidate.Password != "" {
			return candidate, nil
		}

		generated, genErr := generateClickhousePassword()
		if genErr != nil {
			return clickhouseOnboardLogin{}, rerrors.Wrap(genErr, "generate clickhouse admin password")
		}

		candidate.Password = generated

		return candidate, nil
	}

	if password == "" {
		return clickhouseOnboardLogin{}, rerrors.Wrap(
			user_errors.ErrClickhouseCredentialsInvalid, "passwordless clickhouse login failed",
		)
	}

	return clickhouseOnboardLogin{}, rerrors.Wrap(
		user_errors.ErrClickhouseCredentialsInvalid, "clickhouse login verification failed",
	)
}

type clickhouseOnboardLogin struct {
	Username string
	Password string
}

func clickhouseRecreateExtraEnv(
	ctx context.Context, store secrets.Store, serviceName string, req any, containerEnv map[string]string,
) (map[string]string, error) {
	_, normalizedServiceName, err := domain.NormalizeClickhouseName(serviceName)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	bare := strings.TrimPrefix(normalizedServiceName, labels.ClickhouseNamePrefix)

	password, err := store.Get(ctx, domain.ClickhouseAdminPasswordSecretRef(bare))
	if err != nil {
		return nil, rerrors.Wrap(err, "read clickhouse onboard secret for recreate")
	}

	user := ""
	if accessor, ok := req.(interface{ GetClickhouseAdminUsername() string }); ok {
		user = strings.TrimSpace(accessor.GetClickhouseAdminUsername())
	}

	if user == "" {
		user = clickhouseAdminUserFromEnvValue(containerEnv[domain.ClickhouseEnvUser])
	}

	return clickhouseCredentialsEnv(user, password), nil
}

type configureClickhouseOnboardJob struct {
	runtimes container_runtime.RuntimeResolver
	secrets  secrets.Store
	payload  *velez_api.RegisterContainerTaskPayload
}

func (j *configureClickhouseOnboardJob) Do(ctx context.Context) error {
	rt, err := j.runtimes.Runtime(ctx, j.payload.GetEnvironment())
	if err != nil {
		return rerrors.Wrap(err, "resolve runtime for clickhouse onboard config")
	}

	serviceName := j.payload.GetServiceName()

	containerID, info, err := findRecreatedClickhouseContainer(ctx, rt, serviceName, j.payload.GetContainerId())
	if err != nil {
		return rerrors.Wrap(err)
	}

	envMap := parser.ToDockerEnv(info.Config.Env)
	user := clickhouseAdminUserFromEnvValue(j.payload.GetClickhouseAdminUsername())

	if envUser := strings.TrimSpace(envMap[domain.ClickhouseEnvUser]); envUser != "" {
		user = envUser
	}

	bare := strings.TrimPrefix(serviceName, labels.ClickhouseNamePrefix)

	password, err := j.secrets.Get(ctx, domain.ClickhouseAdminPasswordSecretRef(bare))
	if err != nil {
		return rerrors.Wrap(err, "read clickhouse onboard password for config")
	}

	advertisedHost := containerPrimaryIP(info)
	if advertisedHost == loopbackClickhouseHost || advertisedHost == "" {
		advertisedHost = serviceName
	}

	member := clickhouseMemberForEndpoints(
		domain.ClickhouseDefaultKeeperId, domain.ClickhouseDefaultShard, serviceName, advertisedHost,
		uint16(domain.ClickhouseNativePort), uint16(domain.ClickhouseInterserverPort),
		uint16(domain.ClickhouseKeeperClientPort), uint16(domain.ClickhouseRaftPort), advertisedHost,
	)

	xmlData, err := clickhouse.RenderConfig(member, []clickhouse.Member{member}, user, password)
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = applyClickhouseConfigFileOnly(ctx, rt, containerID, xmlData)
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = rt.Restart(ctx, containerID)
	if err != nil {
		return rerrors.Wrap(err, "restart onboarded clickhouse container with keeper config")
	}

	client := clickhouse.NewInspectedExecClient(rt, containerID, user, password)

	err = waitClickhouseClientHealthy(ctx, client, clickhouseHealthTimeout)
	if err != nil {
		return rerrors.Wrap(err, "wait for onboarded clickhouse keeper readiness after config")
	}

	return nil
}

func applyClickhouseConfigFileOnly(
	ctx context.Context, rt container_runtime.ContainerRuntime, containerID string, xmlData []byte,
) error {
	err := rt.CopyToContainer(ctx, containerID, clickhouseOnboardStagingPath, xmlData, clickhouseConfigFileMode)
	if err != nil {
		return rerrors.Wrap(err, "stage onboard clickhouse xml")
	}

	installCmd := []string{
		"sh", "-c", `cp "$1" "$2" && (mv -f "$2" "$3" || cp "$1" "$3")`, "velez-onboard-cfg",
		clickhouseOnboardStagingPath, clickhouseOnboardNextPath, domain.ClickhouseConfigPath,
	}

	err = runExecChecked(ctx, rt, containerID, installCmd)
	if err != nil {
		return rerrors.Wrap(err, "install onboard clickhouse xml")
	}

	return nil
}

func findRecreatedClickhouseContainer(
	ctx context.Context, rt container_runtime.ContainerRuntime, serviceName, fallbackContainerID string,
) (string, container.InspectResponse, error) {
	labelFilter := map[string]string{labels.VervServiceLabel: serviceName}
	listReq := &velez_api.ListSmerds_Request{Label: labelFilter}

	summaries, err := rt.ListContainers(ctx, listReq)
	if err == nil {
		for _, summary := range summaries {
			if !domain.IsClickhouseContainer(summary.Labels, serviceName) {
				continue
			}

			info, found, inspectErr := rt.InspectAny(ctx, summary.ID)
			if inspectErr == nil && found {
				return summary.ID, info, nil
			}
		}
	}

	info, found, err := rt.InspectAny(ctx, fallbackContainerID)
	if err != nil {
		return "", container.InspectResponse{}, rerrors.Wrap(err, "inspect fallback clickhouse container")
	}

	if !found {
		return "", container.InspectResponse{}, rerrors.Wrap(user_errors.ErrClickhouseInstanceNotFound)
	}

	return info.ID, info, nil
}

func waitClickhouseClientHealthy(ctx context.Context, client *clickhouse.Client, timeout time.Duration) error {
	waitCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	ticker := time.NewTicker(clickhousePollInterval)
	defer ticker.Stop()

	for {
		err := probeClickhouseReady(waitCtx, client)
		if err == nil {
			return nil
		}

		select {
		case <-waitCtx.Done():
			return rerrors.Wrap(user_errors.ErrClickhouseKeeperUnavailable, "clickhouse onboard health timeout")
		case <-ticker.C:
		}
	}
}

func (h *registerContainerHandler) appendClickhouseOnboardJobs(
	jobs []NamedJob, payload *velez_api.RegisterContainerTaskPayload,
) []NamedJob {
	if payload.GetPattern() != velez_api.ServicePattern_SERVICE_PATTERN_CLICKHOUSE {
		return jobs
	}

	job := &configureClickhouseOnboardJob{runtimes: h.runtimes, secrets: h.secrets, payload: payload}

	return append(jobs, NamedJob{Name: "configure_clickhouse_onboard", Job: job})
}
