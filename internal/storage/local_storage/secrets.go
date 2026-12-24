package local_storage

import (
	"context"
	"path/filepath"
	"strconv"
	"sync"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"go.redsock.ru/rerrors"

	pb "go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
	"go.vervstack.ru/Velez/internal/storage/container_derived"
	"go.vervstack.ru/Velez/internal/storage/secrets"
)

const (
	dockerSocketPath      = "/var/run/docker.sock"
	sysboxRuntimeName     = "sysbox-runc"
	runningContainerState = "running"
)

// dockerSecrets is the single-node/dev storage.SecretsStorage. Secrets in the
// pgaas scope are read straight back from the instance's running
// container env (pgaas writes POSTGRES_PASSWORD there at deploy time), so they
// survive a Velez restart the same way the container does; Put/Delete for
// that scope are no-ops with a small overlay that only bridges the window
// before the container exists. The runner registration-token ref
// (domain.RunnerRegistrationTokenSecretRef) gets the same
// restart-recovery treatment on Get only - see registrationTokenFromContainer
// - because create_runner.go writes it into the runner container's own env
// (container_derived.RunnerRegistrationTokenEnvVar) regardless of provider. Put/Delete for it,
// and every other scope/key, keep the plain in-memory behaviour of
// secrets.NewStatic, except for the two refs below.
//
// The docker-socket grant (domain.DockerSocketGrantSecretRef) and the
// container isolation (domain.ContainerIsolationSecretRef) also get
// restart-recovery on Get only: without a postgres-backed store they would
// otherwise vanish with the process, and deployWatcher.upgrade would recreate a
// runner without its socket or a dind without sysbox/privileged. They are
// derived from the service's live container - the socket grant only from a
// real host-socket bind mount (never from labels or env, which a client can
// set), the isolation from HostConfig.Runtime/Privileged - and fall back to
// memory for the window before the container exists.
//
// The S3 scope (domain.S3SecretScope) is recovered on Get only as well: the
// Garage admin token and rpc secret from the Garage container's env, the web ui
// password from the sidecar's (domain.S3WebUiPasswordEnv). Per-key secrets are
// asked of Garage by the s3aas service instead.
//
// A registryaas instance password (container_derived.RegistryInstanceSecretRef)
// is recovered on Get only as well, from the registry container's env
// (domain.RegistryPasswordEnv); the container is matched on both
// labels.RegistryaasInstanceLabel and its labels.VervServiceLabel so two
// instances never mix.
type dockerSecrets struct {
	docker   node_clients.Docker
	fallback storage.SecretsStorage

	mu             sync.Mutex
	pendingPgaasPw map[domain.SecretRef]string
}

func newSecretsStorage(docker node_clients.Docker) *dockerSecrets {
	return newSecretsStorageWithStatePath(docker, "")
}

func newSecretsStorageWithStatePath(docker node_clients.Docker, localStatePath string) *dockerSecrets {
	fallback := secrets.NewStatic()
	if localStatePath != "" {
		fallback = secrets.NewFile(filepath.Join(filepath.Dir(localStatePath), "secrets.json"))
	}

	return &dockerSecrets{
		docker:         docker,
		fallback:       fallback,
		pendingPgaasPw: make(map[domain.SecretRef]string),
	}
}

func (d *dockerSecrets) PutSecret(ctx context.Context, ref domain.SecretRef, value string) error {
	if ref.Scope != container_derived.PgaasSecretScope && ref.Scope != domain.SecretScopeCouchdb {
		err := d.fallback.PutSecret(ctx, ref, value)
		if err != nil {
			return rerrors.Wrap(err, "error putting secret")
		}

		return nil
	}

	d.mu.Lock()

	d.pendingPgaasPw[ref] = value

	d.mu.Unlock()

	return nil
}

func (d *dockerSecrets) GetSecret(ctx context.Context, ref domain.SecretRef) (string, error) {
	if ref.Scope != container_derived.PgaasSecretScope && ref.Scope != domain.SecretScopeCouchdb {
		return d.getNonPgaasSecret(ctx, ref)
	}

	var password string

	if ref.Scope == domain.SecretScopeCouchdb {
		serviceName := labels.CouchdbNamePrefix + ref.Owner

		password = d.envFromLabelledContainer(ctx, labels.VervServiceLabel, serviceName, "COUCHDB_PASSWORD")
	} else {
		password = d.passwordFromContainer(ctx, ref.Owner)
	}

	if password != "" {
		d.mu.Lock()
		delete(d.pendingPgaasPw, ref)
		d.mu.Unlock()

		return password, nil
	}

	d.mu.Lock()

	pending, ok := d.pendingPgaasPw[ref]

	d.mu.Unlock()

	if ok {
		return pending, nil
	}

	return "", rerrors.Wrap(user_errors.ErrStorageNotFound)
}

func (d *dockerSecrets) DeleteSecret(ctx context.Context, ref domain.SecretRef) error {
	if ref.Scope != container_derived.PgaasSecretScope && ref.Scope != domain.SecretScopeCouchdb {
		err := d.fallback.DeleteSecret(ctx, ref)
		if err != nil {
			return rerrors.Wrap(err, "error deleting secret")
		}

		return nil
	}

	d.mu.Lock()
	delete(d.pendingPgaasPw, ref)
	d.mu.Unlock()

	return nil
}

func (d *dockerSecrets) ListSecretRefs(ctx context.Context, scope, owner string) ([]domain.SecretRef, error) {
	if scope == domain.SecretScopeCouchdb {
		ref := domain.CouchdbAdminPasswordSecretRef(owner)

		_, err := d.GetSecret(ctx, ref)
		if err != nil {
			return []domain.SecretRef{}, nil //nolint:nilerr // A missing secret means there are no refs.
		}

		return []domain.SecretRef{ref}, nil
	}

	if scope != container_derived.PgaasSecretScope {
		refs, err := d.fallback.ListSecretRefs(ctx, scope, owner)
		if err != nil {
			return nil, rerrors.Wrap(err, "error listing secret refs")
		}

		return refs, nil
	}

	if d.passwordFromContainer(ctx, owner) == "" {
		return []domain.SecretRef{}, nil
	}

	return []domain.SecretRef{container_derived.PgInstanceSecretRef(owner)}, nil
}

func (d *dockerSecrets) getNonPgaasSecret(ctx context.Context, ref domain.SecretRef) (string, error) {
	if ref == domain.RunnerRegistrationTokenSecretRef(ref.Owner) {
		token := d.registrationTokenFromContainer(ctx, ref.Owner)
		if token != "" {
			return token, nil
		}
	}

	if ref == container_derived.RegistryInstanceSecretRef(ref.Owner) {
		password := d.registryPasswordFromContainer(ctx, ref.Owner)
		if password != "" {
			return password, nil
		}
	}

	s3Secret := d.s3SecretFromContainer(ctx, ref)
	if s3Secret != "" {
		return s3Secret, nil
	}

	derived, ok := d.derivedFromServiceContainer(ctx, ref)
	if ok {
		return derived, nil
	}

	value, err := d.fallback.GetSecret(ctx, ref)
	if err != nil {
		return "", rerrors.Wrap(err, "error getting secret")
	}

	return value, nil
}

// passwordFromContainer returns the POSTGRES_PASSWORD of the pgaas instance's
// container, or "" if there is no such container yet or it carries no
// password env. The container name is the instance name (pgaas launches it
// that way), and it must carry labels.PgaasInstanceLabel to be trusted here.
func (d *dockerSecrets) passwordFromContainer(ctx context.Context, name string) string {
	if name == "" {
		return ""
	}

	listReq := &pb.ListSmerds_Request{
		Name:  &name,
		Label: map[string]string{labels.PgaasInstanceLabel: boolLabelValue},
	}

	containers, err := d.docker.ListContainers(ctx, listReq, allEnvironments)
	if err != nil || len(containers) == 0 {
		return ""
	}

	info, err := d.docker.Client().ContainerInspect(ctx, containers[0].ID)
	if err != nil {
		return ""
	}

	return container_derived.EnvValue(info.Config.Env, container_derived.PgaasEnvPassword)
}

// registrationTokenFromContainer returns the runner container's
// container_derived.RunnerRegistrationTokenEnvVar value, or "" if there is no such container
// yet or it carries no such env. Mirrors passwordFromContainer's pattern for
// pgaas - see container_derived.RunnerRegistrationTokenEnvVar for
// why the token is written there regardless of provider.
func (d *dockerSecrets) registrationTokenFromContainer(ctx context.Context, name string) string {
	if name == "" {
		return ""
	}

	listReq := &pb.ListSmerds_Request{
		Name:  &name,
		Label: map[string]string{labels.RunnerInstanceLabel: boolLabelValue},
	}

	containers, err := d.docker.ListContainers(ctx, listReq, allEnvironments)
	if err != nil || len(containers) == 0 {
		return ""
	}

	info, err := d.docker.Client().ContainerInspect(ctx, containers[0].ID)
	if err != nil {
		return ""
	}

	return container_derived.EnvValue(info.Config.Env, container_derived.RunnerRegistrationTokenEnvVar)
}

// s3SecretFromContainer returns the S3 instance secret ref names - the Garage
// admin token and rpc secret from the Garage container's env, the web ui
// password from its sidecar's - or "" for any other ref or while the
// container is not there yet. Key secrets are not stored here; Garage
// returns them itself.
func (d *dockerSecrets) s3SecretFromContainer(ctx context.Context, ref domain.SecretRef) string {
	if ref.Scope != domain.S3SecretScope {
		return ""
	}

	switch ref {
	case domain.S3AdminTokenSecretRef(ref.Owner):
		return d.garageEnv(ctx, ref.Owner, container_derived.S3GarageEnvAdminToken, domain.S3OnboardedAdminTokenEnv)
	case domain.S3RpcSecretRef(ref.Owner):
		return d.garageEnv(ctx, ref.Owner, container_derived.S3GarageEnvRpcSecret, domain.S3OnboardedRpcSecretEnv)
	case domain.S3WebUiPasswordSecretRef(ref.Owner):
		return d.envFromLabelledContainer(ctx, labels.S3WebUiLabel, ref.Owner, domain.S3WebUiPasswordEnv)
	}

	return ""
}

func (d *dockerSecrets) garageEnv(ctx context.Context, name, key, fallbackKey string) string {
	value := d.envFromLabelledContainer(ctx, labels.S3InstanceLabel, name, key)
	if value != "" {
		return value
	}

	return d.envFromLabelledContainer(ctx, labels.S3InstanceLabel, name, fallbackKey)
}

// envFromLabelledContainer returns envKey of the container labelled label=value,
// preferring a running one, or "" if there is none or it carries no such env.
func (d *dockerSecrets) envFromLabelledContainer(ctx context.Context, label, value, envKey string) string {
	return d.envFromContainerWithLabels(ctx, map[string]string{label: value}, envKey)
}

// registryPasswordFromContainer returns the registry instance's
// domain.RegistryPasswordEnv, or "" while the container is not there yet or
// predates the env.
func (d *dockerSecrets) registryPasswordFromContainer(ctx context.Context, instanceName string) string {
	containerLabels := map[string]string{
		labels.RegistryaasInstanceLabel: boolLabelValue,
		labels.VervServiceLabel:         instanceName,
	}

	return d.envFromContainerWithLabels(ctx, containerLabels, domain.RegistryPasswordEnv)
}

func (d *dockerSecrets) envFromContainerWithLabels(
	ctx context.Context, containerLabels map[string]string, envKey string,
) string {
	for _, value := range containerLabels {
		if value == "" {
			return ""
		}
	}

	listReq := &pb.ListSmerds_Request{
		Label: containerLabels,
	}

	containers, err := d.docker.ListContainers(ctx, listReq, allEnvironments)
	if err != nil || len(containers) == 0 {
		return ""
	}

	chosen := containers[0]

	for _, c := range containers {
		if c.State == runningContainerState {
			chosen = c

			break
		}
	}

	info, err := d.docker.Client().ContainerInspect(ctx, chosen.ID)
	if err != nil {
		return ""
	}

	return container_derived.EnvValue(info.Config.Env, envKey)
}

// derivedFromServiceContainer derives the docker-socket grant and the
// container isolation of ref.Key's live container. ok is false when ref is
// neither of those, there is no such container, docker fails, or the
// container shows nothing to derive - the caller then falls back to memory.
func (d *dockerSecrets) derivedFromServiceContainer(ctx context.Context, ref domain.SecretRef) (string, bool) {
	isSocketGrant := ref == domain.DockerSocketGrantSecretRef(ref.Key)
	isIsolation := ref == domain.ContainerIsolationSecretRef(ref.Key)

	if !isSocketGrant && !isIsolation {
		return "", false
	}

	info, ok := d.inspectServiceContainer(ctx, ref.Key)
	if !ok {
		return "", false
	}

	if isSocketGrant {
		return socketGrantFromContainer(info)
	}

	return isolationFromContainer(info)
}

// inspectServiceContainer inspects the container labelled
// labels.VervServiceLabel=name, preferring a running one - the docker name may
// carry an environment suffix, so the label is the identity, as in
// dockerServices.GetByName.
func (d *dockerSecrets) inspectServiceContainer(ctx context.Context, name string) (container.InspectResponse, bool) {
	if name == "" {
		return container.InspectResponse{}, false
	}

	listReq := &pb.ListSmerds_Request{
		Label: map[string]string{labels.VervServiceLabel: name},
	}

	containers, err := d.docker.ListContainers(ctx, listReq, allEnvironments)
	if err != nil || len(containers) == 0 {
		return container.InspectResponse{}, false
	}

	chosen := containers[0]

	for _, c := range containers {
		if c.State == runningContainerState {
			chosen = c

			break
		}
	}

	info, err := d.docker.Client().ContainerInspect(ctx, chosen.ID)
	if err != nil {
		return container.InspectResponse{}, false
	}

	return info, true
}

func socketGrantFromContainer(info container.InspectResponse) (string, bool) {
	for _, m := range info.Mounts {
		if m.Type == mount.TypeBind && m.Destination == dockerSocketPath {
			return strconv.FormatBool(true), true
		}
	}

	return "", false
}

func isolationFromContainer(info container.InspectResponse) (string, bool) {
	if info.HostConfig == nil {
		return "", false
	}

	if info.HostConfig.Runtime == sysboxRuntimeName {
		return domain.ContainerIsolationSysbox, true
	}

	if info.HostConfig.Privileged {
		return domain.ContainerIsolationPrivileged, true
	}

	return "", false
}
