package jobs

import (
	"context"
	"strings"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/couchdb"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/clients/node_clients/docker/dockerutils/parser"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
)

type couchdbLogin struct {
	Username string
	Password string
}

// loadCouchdbLogin resolves CouchDB admin credentials from container env
// (COUCHDB_USER / COUCHDB_PASSWORD) or from the temporary pending secret scope.
func loadCouchdbLogin(
	ctx context.Context,
	secretsStore secrets.Store,
	containerEnv map[string]string,
	bareName string,
	username string,
) (couchdbLogin, error) {
	user := strings.TrimSpace(containerEnv["COUCHDB_USER"])
	if user == "" {
		user = strings.TrimSpace(username)
	}

	if user == "" {
		user = defaultCouchdbAdminUser
	}

	pass := containerEnv["COUCHDB_PASSWORD"]
	if pass == "" && secretsStore != nil {
		pendingPass, err := secretsStore.Get(ctx, domain.CouchdbPendingPasswordSecretRef(bareName))
		if err == nil && pendingPass != "" {
			pass = pendingPass
		}
	}

	if pass == "" {
		return couchdbLogin{}, rerrors.Wrap(user_errors.ErrCouchdbCredentialsRequired)
	}

	return couchdbLogin{
		Username: user,
		Password: pass,
	}, nil
}

// verifyCouchdbSession verifies the resolved credentials against the live CouchDB container.
func verifyCouchdbSession(
	ctx context.Context,
	runtime container_runtime.ContainerRuntime,
	containerName string,
	login couchdbLogin,
) error {
	baseURL, err := couchdb.BaseUrl(ctx, runtime, containerName)
	if err != nil {
		return rerrors.Wrap(err, "error resolving couchdb url for onboarding")
	}

	client := couchdb.NewClient(baseURL, login.Username, login.Password)

	err = client.Verify(ctx)
	if err != nil {
		return rerrors.Wrap(err, "error verifying couchdb admin credentials")
	}

	return nil
}

// couchdbMissingEnv returns COUCHDB_USER/COUCHDB_PASSWORD if missing from containerEnv.
func couchdbMissingEnv(containerEnv map[string]string, login couchdbLogin) map[string]string {
	extra := make(map[string]string)
	if containerEnv["COUCHDB_USER"] == "" {
		extra["COUCHDB_USER"] = login.Username
	}

	if containerEnv["COUCHDB_PASSWORD"] == "" {
		extra["COUCHDB_PASSWORD"] = login.Password
	}

	return extra
}

// upsertCouchdbInstanceOnboard stores the admin password in secrets.Store,
// deletes any pending secret, and upserts the velez.couchdb_instances row.
func upsertCouchdbInstanceOnboard(
	ctx context.Context,
	store storage.Storage,
	secretsStore secrets.Store,
	serviceID int64,
	serviceName string,
	login couchdbLogin,
) error {
	bareName := strings.TrimPrefix(serviceName, labels.CouchdbNamePrefix)
	ref := domain.CouchdbAdminPasswordSecretRef(bareName)

	err := secretsStore.Put(ctx, ref, login.Password)
	if err != nil {
		return rerrors.Wrap(err, "error storing couchdb admin password")
	}

	_ = secretsStore.Delete(ctx, domain.CouchdbPendingPasswordSecretRef(bareName))

	upsertReq := domain.UpsertCouchdbInstanceReq{
		ServiceId:     serviceID,
		AdminUsername: login.Username,
		SecretRef:     ref.String(),
		Port:          int32(couchdb.DefaultContainerPort),
	}

	_, err = store.CouchdbInstances().UpsertCouchdbInstance(ctx, upsertReq)
	if err != nil {
		return rerrors.Wrap(err, "error upserting couchdb instance")
	}

	return nil
}

type verifyCouchdbOnboardJob struct {
	runtimes container_runtime.RuntimeResolver
	secrets  secrets.Store
	payload  *velez_api.RegisterContainerTaskPayload
}

func (j *verifyCouchdbOnboardJob) Do(ctx context.Context) error {
	info, err := inspectRegisteredContainer(ctx, j.runtimes, j.payload)
	if err != nil {
		return rerrors.Wrap(err)
	}

	bareName := strings.TrimPrefix(j.payload.GetServiceName(), labels.CouchdbNamePrefix)

	login, err := loadCouchdbLogin(
		ctx, j.secrets, parser.ToDockerEnv(info.Config.Env), bareName, j.payload.GetCouchdbAdminUsername(),
	)
	if err != nil {
		return rerrors.Wrap(err)
	}

	runtime, err := j.runtimes.Runtime(ctx, j.payload.GetEnvironment())
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = verifyCouchdbSession(ctx, runtime, j.payload.GetContainerId(), login)
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = j.secrets.Put(ctx, domain.CouchdbAdminPasswordSecretRef(bareName), login.Password)
	if err != nil {
		return rerrors.Wrap(err)
	}

	_ = j.secrets.Delete(ctx, domain.CouchdbPendingPasswordSecretRef(bareName))

	return nil
}

type upsertCouchdbOnboardJob struct {
	runtimes container_runtime.RuntimeResolver
	storage  storage.Storage
	secrets  secrets.Store
	payload  *velez_api.RegisterContainerTaskPayload
}

func (j *upsertCouchdbOnboardJob) Do(ctx context.Context) error {
	info, err := inspectRegisteredContainer(ctx, j.runtimes, j.payload)
	if err != nil {
		return rerrors.Wrap(err)
	}

	bareName := strings.TrimPrefix(j.payload.GetServiceName(), labels.CouchdbNamePrefix)

	login, err := loadCouchdbLogin(
		ctx, j.secrets, parser.ToDockerEnv(info.Config.Env), bareName, j.payload.GetCouchdbAdminUsername(),
	)
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = upsertCouchdbInstanceOnboard(
		ctx, j.storage, j.secrets, j.payload.GetServiceId(), j.payload.GetServiceName(), login,
	)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}
