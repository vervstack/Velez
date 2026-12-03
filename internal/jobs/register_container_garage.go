package jobs

import (
	"context"
	"database/sql"
	"maps"
	"net/http"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"github.com/lib/pq"
	"github.com/pelletier/go-toml/v2"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/garage"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/clients/node_clients/docker/dockerutils/parser"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/container_bindings_queries"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/services_queries"
)

const (
	garagePendingSecretScope = "s3-onboarding-pending"
	stepAdoptGarage          = "adopt_garage"
)

func RegisteredGaragePendingSecretRef(owner string) domain.SecretRef {
	ref := domain.S3AdminTokenSecretRef(owner)

	ref.Scope = garagePendingSecretScope

	return ref
}

func DeletePendingGarageSecret(ctx context.Context, store secrets.Store, owner string) error {
	if owner == "" {
		return nil
	}

	err := store.Delete(ctx, RegisteredGaragePendingSecretRef(owner))
	if err != nil && !rerrors.Is(err, user_errors.ErrSecretNotFound) {
		return rerrors.Wrap(err)
	}

	return nil
}

func (h *registerContainerHandler) buildGarageJobs(payload *velez_api.RegisterContainerTaskPayload) []NamedJob {
	job := &registerGarageJob{
		payload: payload, runtimes: h.runtimes, storage: h.dataStorage, secrets: h.secrets,
		adoptionMu: &h.garageAdoptionMu,
	}

	return []NamedJob{{Name: stepAdoptGarage, Job: job}}
}

type registerGarageJob struct {
	payload    *velez_api.RegisterContainerTaskPayload
	runtimes   container_runtime.RuntimeResolver
	storage    storage.Storage
	secrets    secrets.Store
	adoptionMu *sync.Mutex
}

type garageCredentials struct {
	token     string
	rpcSecret string
}

func (j *registerGarageJob) Rollback(ctx context.Context) error {
	return DeletePendingGarageSecret(ctx, j.secrets, j.payload.GetGaragePendingSecretOwner())
}

func (j *registerGarageJob) Do(ctx context.Context) error {
	runtime, err := j.runtimes.Runtime(ctx, j.payload.GetEnvironment())
	if err != nil {
		return rerrors.Wrap(err)
	}

	info, found, err := runtime.InspectAny(ctx, j.payload.GetContainerId())
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = j.checkCandidate(ctx, info, found)
	if err != nil {
		return rerrors.Wrap(err)
	}

	env := parser.ToDockerEnv(info.Config.Env)

	token, err := j.adminToken(ctx, env)
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = verifyGarage(ctx, runtime, info, token)
	if err != nil {
		return rerrors.Wrap(err)
	}

	rpcSecret, err := garagePreservation(ctx, runtime, info, env)
	if err != nil {
		return rerrors.Wrap(err)
	}

	login := garageCredentials{token: token, rpcSecret: rpcSecret}

	if j.storage.IsStatefull() {
		return j.bind(ctx, info, login)
	}

	j.adoptionMu.Lock()
	defer j.adoptionMu.Unlock()

	// Another onboarding task may have completed while this one verified Garage.
	current, found, err := runtime.InspectAny(ctx, info.ID)
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = j.checkCandidate(ctx, current, found)
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = j.adopt(ctx, runtime, current, env, login)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return DeletePendingGarageSecret(ctx, j.secrets, j.payload.GetGaragePendingSecretOwner())
}

func (j *registerGarageJob) checkCandidate(ctx context.Context, info container.InspectResponse, found bool) error {
	if !found || info.Config == nil || info.HostConfig == nil || !isRunningOnboardingSource(info.State) {
		return rerrors.Wrap(user_errors.ErrOnboardingCandidateStale)
	}

	targetLabels := info.Config.Labels
	_, isLinked := targetLabels[labels.VervServiceLabel]

	if isLinked || targetLabels[labels.CreatedWithVelezLabel] == labelTrueValue ||
		targetLabels[labels.S3InstanceLabel] != "" {
		return rerrors.Wrap(user_errors.ErrContainerAlreadyLinked)
	}

	if !domain.IsGarageImage(info.Config.Image) || info.HostConfig.NetworkMode.IsContainer() {
		return rerrors.Wrap(user_errors.ErrOnboardingCandidateStale)
	}

	bindings := j.storage.ContainerBindings()
	if bindings != nil {
		name := strings.TrimPrefix(info.Name, "/")

		isBound, err := containerBindingExists(ctx, bindings, j.payload.GetEnvironment(), name)
		if err != nil {
			return rerrors.Wrap(err)
		}

		if isBound {
			return rerrors.Wrap(user_errors.ErrContainerAlreadyLinked)
		}
	}

	_, err := j.storage.Services().GetByName(ctx, j.payload.GetServiceName())
	if err == nil {
		return rerrors.Wrap(user_errors.ErrS3InstanceAlreadyExists)
	}

	if !rerrors.Is(err, user_errors.ErrStorageNotFound) {
		return rerrors.Wrap(err)
	}

	return nil
}

func (j *registerGarageJob) adminToken(ctx context.Context, env map[string]string) (string, error) {
	token := env[envGarageAdminToken]
	if token == "" && j.payload.GetGaragePendingSecretOwner() != "" {
		ref := RegisteredGaragePendingSecretRef(j.payload.GetGaragePendingSecretOwner())

		var err error

		token, err = readOptionalSecret(ctx, j.secrets, ref)
		if err != nil {
			return "", rerrors.Wrap(err)
		}
	}

	if token == "" {
		return "", rerrors.Wrap(user_errors.ErrGarageAdminTokenRequired)
	}

	return token, nil
}

func verifyGarage(
	ctx context.Context, runtime container_runtime.ContainerRuntime, info container.InspectResponse, token string,
) error {
	adminUrl, err := garage.AdminUrlFromInspect(runtime, info)
	if err != nil {
		return rerrors.Wrap(user_errors.ErrGarageUnreachable)
	}

	client := garage.New(adminUrl, token)

	// Configured tokens have full access. Garage's database-backed tokens
	// use an id.secret format and can restrict individual admin operations.
	if strings.Contains(token, ".") {
		err = verifyGarageTokenScopes(ctx, client)
		if err != nil {
			return rerrors.Wrap(err)
		}
	}

	status, err := client.GetClusterStatus(ctx)
	if err != nil {
		return garageVerifyError(err)
	}

	if len(status.Nodes) != 1 || status.Nodes[0].Role == nil || status.Nodes[0].Role.Capacity == nil ||
		!status.Nodes[0].IsUp {
		return rerrors.Wrap(user_errors.ErrGarageLayout)
	}

	err = client.Health(ctx)
	if err != nil {
		var status *garage.StatusError

		if rerrors.As(err, &status) {
			return rerrors.Wrap(user_errors.ErrGarageLayout)
		}

		return rerrors.Wrap(user_errors.ErrGarageUnreachable)
	}

	return nil
}

func verifyGarageTokenScopes(ctx context.Context, client *garage.Client) error {
	scopes, err := client.GetCurrentAdminTokenScopes(ctx)
	if err != nil {
		return garageVerifyError(err)
	}

	if slices.Contains(scopes, "*") {
		return nil
	}

	required := []string{
		"GetClusterStatus", "ListBuckets", "GetBucketInfo", "CreateBucket", "DeleteBucket",
		"ListKeys", "GetKeyInfo", "CreateKey", "DeleteKey", "AllowBucketKey", "DenyBucketKey",
	}

	for _, scope := range required {
		if !slices.Contains(scopes, scope) {
			return rerrors.Wrap(user_errors.ErrGarageAdminPermissions)
		}
	}

	return nil
}

func garageVerifyError(err error) error {
	var status *garage.StatusError

	if rerrors.As(err, &status) {
		switch {
		case status.Code == http.StatusUnauthorized || status.Code == http.StatusForbidden:
			return rerrors.Wrap(user_errors.ErrGarageAdminTokenRejected)
		case status.Code >= http.StatusBadRequest && status.Code < http.StatusInternalServerError:
			return rerrors.Wrap(user_errors.ErrGarageAdminPermissions)
		}
	}

	return rerrors.Wrap(user_errors.ErrGarageUnreachable)
}

type garageDiskConfig struct {
	MetadataDir          string `toml:"metadata_dir"`
	MetadataSnapshotsDir string `toml:"metadata_snapshots_dir"`
	RpcSecret            string `toml:"rpc_secret"`
	RpcSecretFile        string `toml:"rpc_secret_file"`
}

func garagePreservation(
	ctx context.Context, runtime container_runtime.ContainerRuntime, info container.InspectResponse, env map[string]string,
) (string, error) {
	if info.HostConfig.AutoRemove {
		return "", rerrors.Wrap(user_errors.ErrGaragePreservation)
	}

	file := domain.GarageConfigPath(info.Args, env)

	content, err := container_runtime.ReadInspectedContainerFile(ctx, runtime, info.ID, file)
	if err != nil || len(content) == 0 {
		return "", rerrors.Wrap(user_errors.ErrGaragePreservation)
	}

	var cfg garageDiskConfig

	err = toml.Unmarshal(content, &cfg)
	if err != nil || !garageMountPreserved(info.Mounts, cfg.MetadataDir) || !garageDataPreserved(info.Mounts, content) {
		return "", rerrors.Wrap(user_errors.ErrGaragePreservation)
	}

	if cfg.MetadataSnapshotsDir != "" && !garageMountPreserved(info.Mounts, cfg.MetadataSnapshotsDir) {
		return "", rerrors.Wrap(user_errors.ErrGaragePreservation)
	}

	rpcSecret := env[envGarageRpcSecret]
	if rpcSecret != "" {
		return rpcSecret, nil
	}

	secretFile := env["GARAGE_RPC_SECRET_FILE"]
	if secretFile == "" {
		secretFile = cfg.RpcSecretFile
	}

	if secretFile == "" {
		return cfg.RpcSecret, nil
	}

	secret, err := container_runtime.ReadInspectedContainerFile(ctx, runtime, info.ID, secretFile)
	if err != nil {
		return "", rerrors.Wrap(user_errors.ErrGaragePreservation)
	}

	return strings.TrimSpace(string(secret)), nil
}

func garageDataPreserved(mounts []container.MountPoint, content []byte) bool {
	var single struct {
		DataDir string `toml:"data_dir"`
	}

	err := toml.Unmarshal(content, &single)
	if err == nil {
		return garageMountPreserved(mounts, single.DataDir)
	}

	var multi struct {
		DataDir []struct {
			Path string `toml:"path"`
		} `toml:"data_dir"`
	}

	err = toml.Unmarshal(content, &multi)
	if err != nil || len(multi.DataDir) == 0 {
		return false
	}

	for _, dir := range multi.DataDir {
		if !garageMountPreserved(mounts, dir.Path) {
			return false
		}
	}

	return true
}

func garageMountPreserved(mounts []container.MountPoint, dir string) bool {
	if !path.IsAbs(dir) {
		return false
	}

	dir = path.Clean(dir)

	var covering container.MountPoint

	for _, point := range mounts {
		target := path.Clean(point.Destination)
		if target == dir || strings.HasPrefix(dir, strings.TrimSuffix(target, "/")+"/") {
			if len(point.Destination) > len(covering.Destination) {
				covering = point
			}
		}

		if strings.HasPrefix(target, strings.TrimSuffix(dir, "/")+"/") && !isPersistentGarageMount(point) {
			return false
		}
	}

	return isPersistentGarageMount(covering)
}

func isPersistentGarageMount(point container.MountPoint) bool {
	return (point.Type == mount.TypeBind && point.Source != "") || (point.Type == mount.TypeVolume && point.Name != "")
}

func (j *registerGarageJob) adopt(
	ctx context.Context, runtime container_runtime.ContainerRuntime, info container.InspectResponse,
	env map[string]string, login garageCredentials,
) error {
	replacer, ok := runtime.(container_runtime.ReversibleContainerReplacer)
	if !ok {
		return rerrors.Wrap(user_errors.ErrGaragePreservation)
	}

	targetLabels := maps.Clone(info.Config.Labels)
	if targetLabels == nil {
		targetLabels = make(map[string]string)
	}

	maps.Copy(targetLabels, registeredServiceLabels(j.payload.GetServiceName()))

	targetLabels[labels.S3InstanceLabel] = j.payload.GetS3InstanceName()
	targetLabels[labels.OnboardedFromLabel] = info.ID

	var extraEnv []string

	if env[envGarageAdminToken] == "" {
		extraEnv = append(extraEnv, domain.S3OnboardedAdminTokenEnv+"="+login.token)
	}

	if env[envGarageRpcSecret] == "" && login.rpcSecret != "" {
		extraEnv = append(extraEnv, domain.S3OnboardedRpcSecretEnv+"="+login.rpcSecret)
	}

	err := replacer.AdoptContainer(ctx, info, targetLabels, extraEnv, waitForReplacementGarage(ctx, runtime))
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func waitForReplacementGarage(ctx context.Context, runtime container_runtime.ContainerRuntime) func(string) error {
	return func(id string) error {
		info, found, err := runtime.InspectAny(ctx, id)
		if err != nil {
			return rerrors.Wrap(err)
		}

		if !found || !isRunningOnboardingSource(info.State) {
			return rerrors.Wrap(user_errors.ErrGarageUnreachable)
		}

		url, err := garage.AdminUrlFromInspect(runtime, info)
		if err != nil {
			return rerrors.Wrap(user_errors.ErrGarageUnreachable)
		}

		err = waitGarageHealthy(ctx, garage.New(url, ""))
		if err != nil {
			return rerrors.Wrap(user_errors.ErrGarageLayout)
		}

		return nil
	}
}

func (j *registerGarageJob) bind(ctx context.Context, info container.InspectResponse, login garageCredentials) error {
	serviceName := j.payload.GetServiceName()
	extraLabels := map[string]string{
		labels.S3InstanceLabel:    j.payload.GetS3InstanceName(),
		labels.OnboardedFromLabel: info.ID,
	}

	spec, err := OnboardingContainerSpec(info, j.payload.GetEnvironment(), serviceName, extraLabels)
	if err != nil {
		return rerrors.Wrap(err)
	}

	delete(spec.GetEnv(), envGarageAdminToken)
	delete(spec.GetEnv(), envGarageRpcSecret)

	err = j.storage.TxManager().Execute(func(tx *sql.Tx) error {
		serviceParams := services_queries.CreateAdoptedServiceParams{
			Name: serviceName, DisplayName: j.payload.GetS3InstanceName(),
		}

		serviceId, txErr := services_queries.New(tx).CreateAdoptedService(ctx, serviceParams)
		if txErr != nil {
			return garageBindingConflict(txErr, user_errors.ErrS3InstanceAlreadyExists)
		}

		bindingParams := container_bindings_queries.CreateContainerBindingParams{
			ServiceID: serviceId, NodeID: domain.SelfNodeId, Environment: j.payload.GetEnvironment(),
			ContainerName: spec.GetName(),
		}

		txErr = container_bindings_queries.New(tx).CreateContainerBinding(ctx, bindingParams)
		if txErr != nil {
			return garageBindingConflict(txErr, user_errors.ErrContainerAlreadyLinked)
		}

		binding := domain.ContainerBinding{
			ServiceId: serviceId, NodeId: bindingParams.NodeID, ContainerName: bindingParams.ContainerName,
		}

		txErr = CreateBoundDeployment(ctx, j.storage.Deployments().WithTx(tx), spec, binding)
		if txErr != nil {
			return rerrors.Wrap(txErr)
		}

		store := secrets.NewForTransaction(tx)

		txErr = putBoundGarageSecrets(ctx, store, j.payload.GetS3InstanceName(), login)
		if txErr != nil {
			return rerrors.Wrap(txErr)
		}

		return DeletePendingGarageSecret(ctx, store, j.payload.GetGaragePendingSecretOwner())
	})
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func garageBindingConflict(err, conflict error) error {
	var unique *pq.Error

	if rerrors.As(err, &unique) && unique.Code == "23505" {
		return rerrors.Wrap(conflict)
	}

	return rerrors.Wrap(err)
}

func putBoundGarageSecrets(ctx context.Context, store secrets.Store, name string, login garageCredentials) error {
	values := map[domain.SecretRef]string{
		domain.S3AdminTokenSecretRef(name): login.token,
		domain.S3RpcSecretRef(name):        login.rpcSecret,
	}

	for ref, value := range values {
		err := store.Put(ctx, ref, value)
		if err != nil {
			return rerrors.Wrap(err)
		}
	}

	return nil
}
