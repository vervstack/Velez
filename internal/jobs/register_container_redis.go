package jobs

import (
	"context"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	redisclient "go.vervstack.ru/Velez/internal/clients/redis"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
)

const (
	redisOnboardAofTimeout = 20 * time.Second
	redisOnboardAofPoll    = 200 * time.Millisecond
)

func redisOnboardBare(payload *velez_api.RegisterContainerTaskPayload) string {
	if name := payload.GetRedisInstanceName(); name != "" {
		return strings.TrimPrefix(name, labels.RedisNamePrefix)
	}

	return strings.TrimPrefix(payload.GetServiceName(), labels.RedisNamePrefix)
}

func loadRedisOnboardPassword(
	ctx context.Context, store secrets.Store, pendingOwner string, containerEnv map[string]string,
) (string, error) {
	if store != nil && pendingOwner != "" {
		pw, err := store.Get(ctx, domain.RedisPendingPasswordSecretRef(pendingOwner))
		if err == nil && pw != "" {
			return pw, nil
		}

		if err != nil && !rerrors.Is(err, user_errors.ErrSecretNotFound) {
			return "", rerrors.Wrap(err)
		}
	}

	pw := containerEnv[domain.RedisAdminPasswordEnv]
	if pw != "" {
		return pw, nil
	}

	return "", rerrors.Wrap(user_errors.ErrRedisPasswordNotFound)
}

type verifyRedisOnboardJob struct {
	runtimes             container_runtime.RuntimeResolver
	secrets              secrets.Store
	payload              *velez_api.RegisterContainerTaskPayload
	allowPasswordlessNew bool
}

func (j *verifyRedisOnboardJob) Do(ctx context.Context) error {
	info, err := inspectRegisteredContainer(ctx, j.runtimes, j.payload)
	if err != nil {
		return rerrors.Wrap(err)
	}

	rt, err := j.runtimes.Runtime(ctx, j.payload.GetEnvironment())
	if err != nil {
		return rerrors.Wrap(err)
	}

	containerEnv := map[string]string{}

	for _, entry := range info.Config.Env {
		key, value, ok := strings.Cut(entry, "=")
		if ok {
			containerEnv[key] = value
		}
	}

	password, loadErr := loadRedisOnboardPassword(
		ctx, j.secrets, j.payload.GetRedisPendingSecretOwner(), containerEnv,
	)
	if loadErr != nil && !rerrors.Is(loadErr, user_errors.ErrRedisPasswordNotFound) {
		return rerrors.Wrap(loadErr)
	}

	containerID := info.ID
	if containerID == "" {
		containerID = j.payload.GetContainerId()
	}

	targetPassword, currentAuthPassword, verified, verErr := j.resolveVerifiedPassword(ctx, rt, containerID, password)
	if verErr != nil {
		return rerrors.Wrap(verErr)
	}

	if !verified {
		return rerrors.Wrap(user_errors.ErrRedisLoginFailed)
	}

	if j.allowPasswordlessNew {
		err = ensureRedisOnboardAof(ctx, rt, containerID, currentAuthPassword)
		if err != nil {
			return rerrors.Wrap(err)
		}
	}

	return j.persistPending(ctx, targetPassword)
}

func (j *verifyRedisOnboardJob) resolveVerifiedPassword(
	ctx context.Context, rt container_runtime.ContainerRuntime, containerID, password string,
) (string, string, bool, error) {
	if password != "" {
		ok, pingErr := redisclient.PingInspected(ctx, rt, containerID, password)
		if pingErr != nil {
			return "", "", false, rerrors.Wrap(pingErr)
		}

		if ok {
			return password, password, true, nil
		}
	}

	if !j.allowPasswordlessNew {
		return "", "", false, nil
	}

	noAuthOk, noAuthErr := redisclient.PingInspected(ctx, rt, containerID, "")
	if noAuthErr != nil {
		return "", "", false, rerrors.Wrap(noAuthErr)
	}

	if !noAuthOk {
		return "", "", false, nil
	}

	generated, genErr := generateRedisPassword()
	if genErr != nil {
		return "", "", false, rerrors.Wrap(genErr)
	}

	return generated, "", true, nil
}

func ensureRedisOnboardAof(
	ctx context.Context, rt container_runtime.ContainerRuntime, containerID, currentPassword string,
) error {
	_, exitCode, err := redisclient.ExecInspected(
		ctx, rt, containerID, currentPassword, "CONFIG", "SET", "appendonly", "yes",
	)
	if err != nil {
		return rerrors.Wrap(err, "error enabling Redis AOF before onboarding recreate")
	}

	if exitCode != 0 {
		return rerrors.Wrap(user_errors.ErrRedisOnboardAofFailed)
	}

	waitCtx, cancel := context.WithTimeout(ctx, redisOnboardAofTimeout)
	defer cancel()

	for {
		out, infoCode, infoErr := redisclient.ExecInspected(ctx, rt, containerID, currentPassword, "INFO", "persistence")
		text := string(out)

		if infoErr == nil && infoCode == 0 &&
			strings.Contains(text, "aof_enabled:1") &&
			!strings.Contains(text, "aof_rewrite_in_progress:1") {
			return nil
		}

		select {
		case <-waitCtx.Done():
			return rerrors.Wrap(user_errors.ErrRedisOnboardAofFailed)
		case <-time.After(redisOnboardAofPoll):
		}
	}
}

func (j *verifyRedisOnboardJob) persistPending(ctx context.Context, password string) error {
	owner := j.payload.GetRedisPendingSecretOwner()
	if owner == "" {
		return rerrors.Wrap(user_errors.ErrRedisRequestRequired)
	}

	err := j.secrets.Put(ctx, domain.RedisPendingPasswordSecretRef(owner), password)
	if err != nil {
		return rerrors.Wrap(err, "error storing verified redis password in pending scope")
	}

	return nil
}

type storeRedisOnboardJob struct {
	secrets secrets.Store
	payload *velez_api.RegisterContainerTaskPayload
}

func (j *storeRedisOnboardJob) Do(ctx context.Context) error {
	owner := j.payload.GetRedisPendingSecretOwner()
	password := ""

	if owner != "" {
		pw, err := j.secrets.Get(ctx, domain.RedisPendingPasswordSecretRef(owner))
		if err == nil {
			password = pw
		} else if !rerrors.Is(err, user_errors.ErrSecretNotFound) {
			return rerrors.Wrap(err)
		}
	}

	if password == "" {
		return rerrors.Wrap(user_errors.ErrRedisPasswordNotFound)
	}

	err := j.secrets.Put(ctx, domain.RedisAdminPasswordSecretRef(redisOnboardBare(j.payload)), password)
	if err != nil {
		return rerrors.Wrap(err, "error storing final redis admin password")
	}

	if owner != "" {
		delErr := j.secrets.Delete(ctx, domain.RedisPendingPasswordSecretRef(owner))
		if delErr != nil && !rerrors.Is(delErr, user_errors.ErrSecretNotFound) {
			return rerrors.Wrap(delErr, "error deleting pending redis password after onboarding")
		}
	}

	return nil
}

// redisOnboardCommand builds the shell command applied on recreate so Redis keeps
// requirepass + masterauth and preserves user args without old plaintext auth flags.
func redisOnboardCommand(info container.InspectResponse) string {
	var raw []string

	if info.Config != nil {
		raw = info.Config.Cmd
	}

	extra := filterRedisServerArgs(raw)

	return domain.RedisServerShellCommand(extra...)
}

func filterRedisServerArgs(raw []string) []string {
	if len(raw) > 0 && raw[0] == "sh" {
		return nil
	}

	extra := make([]string, 0, len(raw))
	skipNext := false

	for i, arg := range raw {
		if skipNext {
			skipNext = false

			continue
		}

		if i == 0 && arg == "redis-server" {
			continue
		}

		switch arg {
		case "--requirepass", "--masterauth", "--appendonly", "-a":
			skipNext = true

			continue
		}

		if strings.HasPrefix(arg, "--requirepass=") || strings.HasPrefix(arg, "--masterauth=") ||
			strings.HasPrefix(arg, "--appendonly=") {
			continue
		}

		extra = append(extra, arg)
	}

	return extra
}

func redisPendingOwnerOf(v any) string {
	withOwner, ok := v.(interface{ GetRedisPendingSecretOwner() string })
	if !ok {
		return ""
	}

	return withOwner.GetRedisPendingSecretOwner()
}

func deletePendingRedisSecret(ctx context.Context, store secrets.Store, owner string) error {
	if store == nil || owner == "" {
		return nil
	}

	err := store.Delete(ctx, domain.RedisPendingPasswordSecretRef(owner))
	if err != nil && !rerrors.Is(err, user_errors.ErrSecretNotFound) {
		return rerrors.Wrap(err, "error deleting pending redis secret")
	}

	return nil
}

type syncRedisDescriptorJob struct {
	runtimes    container_runtime.RuntimeResolver
	dataStorage storage.Storage
	payload     *velez_api.RegisterContainerTaskPayload
}

func (j *syncRedisDescriptorJob) Do(ctx context.Context) error {
	files, err := j.dataStorage.Vervonomicons().Get(ctx, j.payload.GetServiceName())
	if err != nil {
		return rerrors.Wrap(err, "error reading stored redis vervonomicon")
	}

	if len(files) == 0 {
		return nil
	}

	rt, err := j.runtimes.Runtime(ctx, j.payload.GetEnvironment())
	if err != nil {
		return rerrors.Wrap(err)
	}

	candidates := []string{
		j.payload.GetContainerName(),
		j.payload.GetServiceName(),
		j.payload.GetContainerId(),
	}

	var service container.InspectResponse

	found := false

	for _, id := range candidates {
		if id == "" {
			continue
		}

		info, ok, inspectErr := rt.InspectAny(ctx, id)
		if inspectErr != nil {
			return rerrors.Wrap(inspectErr)
		}

		if ok && info.Config != nil {
			service = info
			found = true

			break
		}
	}

	if !found {
		return rerrors.Wrap(user_errors.ErrRegisterContainerNotFound)
	}

	opts := vervonomicon.OnboardOptions{
		ServiceName:    j.payload.GetServiceName(),
		Environment:    j.payload.GetEnvironment(),
		IsKeepingPorts: j.payload.GetIsOnboardKeepingPorts(),
		IsCluster:      j.payload.GetIsOnboardCluster(),
		ImageTag:       j.payload.GetImageTag(),
		BindMountLinks: j.payload.GetBindMountLinks(),
		Ports:          j.payload.GetPorts(),
		ImageName:      j.payload.GetTargetImage(),
	}

	updated, err := vervonomicon.OnboardFiles(files, service, service, opts)
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = j.dataStorage.Vervonomicons().Put(ctx, j.payload.GetServiceName(), updated)
	if err != nil {
		return rerrors.Wrap(err, "error updating redis vervonomicon after onboarding")
	}

	return nil
}
