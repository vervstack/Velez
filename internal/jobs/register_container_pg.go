package jobs

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/clients/node_clients/docker/dockerutils/parser"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/register_preview"
	"go.vervstack.ru/Velez/internal/patterns/db_patterns/pg_pattern"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
)

const (
	stepVerifyPgLogin    = "verify_pg_login"
	stepStorePgSecret    = "store_pg_secret"
	stepUpsertPgInstance = "upsert_pg_instance"

	labelTrueValue = "true"

	pgaasSecretScope        = "pgaas"
	pgaasSecretKey          = "password"
	pgaasPendingSecretScope = "pgaas-pending"

	registeredPgDefaultDbName = "postgres"
	registeredPgLoginTimeout  = 10 * time.Second
	pgConnectTimeoutEnv       = "PGCONNECT_TIMEOUT=5"
)

type pgLogin struct {
	superuser string
	password  string
	dbName    string
}

type registerPgLoginAccessor interface {
	GetPgSuperuser() string
	GetPgPendingSecretOwner() string
}

type registerPgLoginSetter interface {
	SetPgSuperuser(v string)
}

// resolvePgLogin reads the admin login from the container env; the request
// user and the passwords held in the secrets store fill only what the env
// lacks, the pending (request-supplied) password ahead of the stored one.
func resolvePgLogin(
	containerEnv map[string]string, superuser, pendingPassword, storedPassword string,
) (pgLogin, error) {
	login := pgLogin{
		superuser: containerEnv[pg_pattern.UserEnvVariable],
		password:  containerEnv[pg_pattern.PasswordEnvVariable],
		dbName:    containerEnv[pg_pattern.DbEnvVariable],
	}

	if login.superuser == "" {
		login.superuser = superuser
	}

	if login.password == "" {
		login.password = pendingPassword
	}

	if login.password == "" {
		login.password = storedPassword
	}

	if login.dbName == "" {
		login.dbName = registeredPgDefaultDbName
	}

	if login.superuser == "" || login.password == "" {
		return pgLogin{}, rerrors.Wrap(user_errors.ErrPgCredentialsRequired)
	}

	return login, nil
}

// pgMissingEnv are the login env keys the container lacks, valued from the
// effective login - what a recreated container needs so Velez can read the
// login back from its env.
func pgMissingEnv(containerEnv map[string]string, login pgLogin) map[string]string {
	missing := make(map[string]string)

	if containerEnv[pg_pattern.UserEnvVariable] == "" {
		missing[pg_pattern.UserEnvVariable] = login.superuser
	}

	if containerEnv[pg_pattern.PasswordEnvVariable] == "" {
		missing[pg_pattern.PasswordEnvVariable] = login.password
	}

	return missing
}

// registeredPatternLabels are the labels a pattern adds to the service labels.
func registeredPatternLabels(pattern velez_api.ServicePattern) map[string]string {
	return register_preview.RegisteredPatternLabels(pattern)
}

func registeredLabels(serviceName string, pattern velez_api.ServicePattern) map[string]string {
	return register_preview.RegisteredLabels(serviceName, pattern)
}

func registeredPgSecretRef(serviceName string) domain.SecretRef {
	return domain.SecretRef{Scope: pgaasSecretScope, Owner: serviceName, Key: pgaasSecretKey}
}

// RegisteredPgPendingSecretRef holds the password a register request supplied
// until store_pg_secret moves it to its final ref; owner is the task entity id.
func RegisteredPgPendingSecretRef(owner string) domain.SecretRef {
	return domain.SecretRef{Scope: pgaasPendingSecretScope, Owner: owner, Key: pgaasSecretKey}
}

func readPgSecret(ctx context.Context, store secrets.Store, ref domain.SecretRef) (string, error) {
	value, err := store.Get(ctx, ref)
	if rerrors.Is(err, user_errors.ErrSecretNotFound) {
		return "", nil
	}

	if err != nil {
		return "", rerrors.Wrap(err, "error reading pg secret")
	}

	return value, nil
}

func deletePendingPgSecret(ctx context.Context, store secrets.Store, owner string) error {
	if owner == "" {
		return nil
	}

	err := store.Delete(ctx, RegisteredPgPendingSecretRef(owner))
	if err != nil && !rerrors.Is(err, user_errors.ErrSecretNotFound) {
		return rerrors.Wrap(err, "error deleting pending pg secret")
	}

	return nil
}

// loadPgLogin resolves the login the way verify does; includeStored also
// falls back to the final secret, for the jobs that run after store_pg_secret.
func loadPgLogin(
	ctx context.Context,
	store secrets.Store,
	containerEnv map[string]string,
	req registerRequestAccessor,
	pg registerPgLoginAccessor,
	includeStored bool,
) (pgLogin, error) {
	var pending, stored string

	owner := pg.GetPgPendingSecretOwner()
	if owner != "" {
		value, err := readPgSecret(ctx, store, RegisteredPgPendingSecretRef(owner))
		if err != nil {
			return pgLogin{}, rerrors.Wrap(err)
		}

		pending = value
	}

	if includeStored {
		value, err := readPgSecret(ctx, store, registeredPgSecretRef(req.GetServiceName()))
		if err != nil {
			return pgLogin{}, rerrors.Wrap(err)
		}

		stored = value
	}

	login, err := resolvePgLogin(containerEnv, pg.GetPgSuperuser(), pending, stored)
	if err != nil {
		return pgLogin{}, rerrors.Wrap(err)
	}

	return login, nil
}

// containerPrimaryIP picks one of the container's own interface IPs (sorted
// network name order, deterministic). The official Postgres image marks
// 127.0.0.1/32 as trust in pg_hba.conf, so psql must connect to this address
// (not loopback) to exercise real password authentication.
func containerPrimaryIP(info container.InspectResponse) string {
	if info.NetworkSettings == nil {
		return s3LoopbackHost
	}

	names := make([]string, 0, len(info.NetworkSettings.Networks))
	for name := range info.NetworkSettings.Networks {
		names = append(names, name)
	}

	slices.Sort(names)

	for _, name := range names {
		endpoint := info.NetworkSettings.Networks[name]
		if endpoint != nil && endpoint.IPAddress != "" {
			return endpoint.IPAddress
		}
	}

	return s3LoopbackHost
}

// verifyPgLoginExec authenticates psql against Postgres inside the candidate
// container on its own interface IP, so verification works for unpublished
// containers and when Velez shares no Docker network with them.
func verifyPgLoginExec(
	ctx context.Context,
	runtime container_runtime.ContainerRuntime,
	info container.InspectResponse,
	login pgLogin,
) error {
	execCtx, cancel := context.WithTimeout(ctx, registeredPgLoginTimeout)
	defer cancel()

	cfg := container.ExecOptions{
		Env: []string{"PGPASSWORD=" + login.password, pgConnectTimeoutEnv},
		Cmd: []string{
			"psql", "-h", containerPrimaryIP(info), "-p", strconv.Itoa(pgDefaultPort),
			"-U", login.superuser, "-d", login.dbName, "-w", "-v", "ON_ERROR_STOP=1", "-tAc", "SELECT 1",
		},
		AttachStdout: true,
		AttachStderr: true,
	}

	output, exitCode, err := container_runtime.ExecInspectedContainer(execCtx, runtime, info.ID, cfg)
	if err != nil {
		return rerrors.Wrap(err, "error executing psql login check")
	}

	if exitCode != 0 {
		detail := strings.TrimSpace(string(output))
		failure := rerrors.Join(
			user_errors.ErrPgLoginFailed,
			rerrors.New(fmt.Sprintf("psql exited with code %d: %s", exitCode, detail)),
		)

		return rerrors.Wrap(failure)
	}

	return nil
}

// verifyPgLoginJob checks the resolved login inside the candidate container
// before anything is written or restarted. The password is never put into the
// payload or logged.
type verifyPgLoginJob struct {
	runtimes container_runtime.RuntimeResolver
	secrets  secrets.Store

	req registerRequestAccessor
	pg  registerPgLoginAccessor
	ctx registerPgLoginSetter
}

func (j *verifyPgLoginJob) Do(ctx context.Context) error {
	info, err := inspectRegisteredContainer(ctx, j.runtimes, j.req)
	if err != nil {
		return rerrors.Wrap(err)
	}

	if !isRunningOnboardingSource(info.State) {
		return rerrors.Wrap(user_errors.ErrOnboardingCandidateStale)
	}

	login, err := loadPgLogin(ctx, j.secrets, parser.ToDockerEnv(info.Config.Env), j.req, j.pg, false)
	if err != nil {
		return rerrors.Wrap(err)
	}

	runtime, err := j.runtimes.Runtime(ctx, j.req.GetEnvironment())
	if err != nil {
		return rerrors.Wrap(err, "error resolving container runtime")
	}

	err = verifyPgLoginExec(ctx, runtime, info, login)
	if err != nil {
		return rerrors.Wrap(err)
	}

	j.ctx.SetPgSuperuser(login.superuser)

	return nil
}

func registeredContainerAddress(
	ctx context.Context,
	runtimes container_runtime.RuntimeResolver,
	req registerRequestAccessor,
	info container.InspectResponse,
	containerPort int,
) (string, error) {
	runtime, err := runtimes.Runtime(ctx, req.GetEnvironment())
	if err != nil {
		return "", rerrors.Wrap(err, "error resolving container runtime")
	}

	address, err := runtime.ContainerAddress(info, containerPort)
	if err != nil {
		return "", rerrors.Wrap(err, "error resolving container address")
	}

	return address, nil
}

func inspectRegisteredContainer(
	ctx context.Context, runtimes container_runtime.RuntimeResolver, req registerRequestAccessor,
) (container.InspectResponse, error) {
	runtime, err := runtimes.Runtime(ctx, req.GetEnvironment())
	if err != nil {
		return container.InspectResponse{}, rerrors.Wrap(err, "error resolving container runtime")
	}

	info, found, err := runtime.InspectAny(ctx, req.GetContainerId())
	if err != nil {
		return container.InspectResponse{}, rerrors.Wrap(err, "error inspecting container")
	}

	if !found || info.Config == nil {
		return container.InspectResponse{}, rerrors.Wrap(user_errors.ErrOnboardingCandidateStale)
	}

	return info, nil
}

// storePgSecretJob writes the final pgaas secret from the resolved login and
// drops the pending one.
type storePgSecretJob struct {
	runtimes container_runtime.RuntimeResolver
	secrets  secrets.Store

	req registerRequestAccessor
	pg  registerPgLoginAccessor
}

func (j *storePgSecretJob) Do(ctx context.Context) error {
	info, err := inspectRegisteredContainer(ctx, j.runtimes, j.req)
	if err != nil {
		return rerrors.Wrap(err)
	}

	login, err := loadPgLogin(ctx, j.secrets, parser.ToDockerEnv(info.Config.Env), j.req, j.pg, false)
	if err != nil {
		return rerrors.Wrap(err)
	}

	ref := registeredPgSecretRef(j.req.GetServiceName())

	err = j.secrets.Put(ctx, ref, login.password)
	if err != nil {
		return rerrors.Wrap(err, "error storing pg password")
	}

	err = deletePendingPgSecret(ctx, j.secrets, j.pg.GetPgPendingSecretOwner())
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

// upsertPgInstanceJob runs right after the bind transaction: PgInstances has
// no WithTx, and the upsert is idempotent.
type upsertPgInstanceJob struct {
	dataStorage storage.Storage
	runtimes    container_runtime.RuntimeResolver
	secrets     secrets.Store

	req     registerRequestAccessor
	pg      registerPgLoginAccessor
	service registeredServiceAccessor
}

func (j *upsertPgInstanceJob) Do(ctx context.Context) error {
	info, err := inspectRegisteredContainer(ctx, j.runtimes, j.req)
	if err != nil {
		return rerrors.Wrap(err)
	}

	login, err := loadPgLogin(ctx, j.secrets, parser.ToDockerEnv(info.Config.Env), j.req, j.pg, true)
	if err != nil {
		return rerrors.Wrap(err)
	}

	upsertReq := domain.UpsertPgInstanceReq{
		ServiceId: j.service.GetServiceId(),
		DbName:    login.dbName,
		Username:  login.superuser,
		SecretRef: registeredPgSecretRef(j.req.GetServiceName()).String(),
		Port:      pgDefaultPort,
	}

	_, err = j.dataStorage.PgInstances().UpsertPgInstance(ctx, upsertReq)
	if err != nil {
		return rerrors.Wrap(err, "error upserting pg instance row")
	}

	return nil
}
