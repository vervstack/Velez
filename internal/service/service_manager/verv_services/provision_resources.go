package verv_services

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"maps"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/rs/zerolog/log"
	"go.redsock.ru/rerrors"
	"go.vervstack.ru/matreshka/pkg/matreshka"
	"google.golang.org/protobuf/proto"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage/environments"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/tasks_queries"
)

const (
	declarativeResourceProvisionTimeout = 5 * time.Minute

	bareInstanceNameMaxLen   = 32
	bareInstanceHashBytes    = 3
	bareInstanceFallbackSlug = "resource"
	clickhouseEnvURLKey      = "clickhouse_url"
	redisEnvHostKey          = "DATA-SOURCES_REDIS_HOST"
	redisEnvPortKey          = "DATA-SOURCES_REDIS_PORT"
	redisEnvPwdKey           = "DATA-SOURCES_REDIS_PWD"
	clickhouseEnvURL         = "CLICKHOUSE_URL"
	clickhouseEnvUser        = "CLICKHOUSE_USER"
	clickhouseEnvPassword    = "CLICKHOUSE_PASSWORD"
	sidecarLabelEnabled      = "true"
	outcomeProvisioned       = "provisioned"
	outcomeAlreadyConnected  = "already_connected"
	outcomeExternalConnected = "external_already_connected"
)

// DeclarativeTaskEngine is the narrow jobs engine seam used to enqueue and await
// AAS create tasks for declarative resources.
type DeclarativeTaskEngine interface {
	EnqueueReplacing(
		ctx context.Context, entityID, action string, initialContext any,
	) (tasks_queries.VelezTask, error)
	WatchAfter(
		ctx context.Context, entityID, action string, afterTaskId int64,
	) <-chan tasks_queries.VelezTask
	Latest(
		ctx context.Context, entityID, action string,
	) (sql.Null[tasks_queries.VelezTask], error)
}

// DeclarativeRedisCredentials resolves internal Redis endpoints and passwords.
type DeclarativeRedisCredentials interface {
	GetInstanceCredentials(
		ctx context.Context, name string,
	) (*velez_api.GetRedisInstanceCredentials_Response, error)
}

// DeclarativeClickhouseCredentials resolves internal ClickHouse URLs and passwords.
type DeclarativeClickhouseCredentials interface {
	GetInstanceCredentials(
		ctx context.Context, name string,
	) (*velez_api.GetClickhouseInstanceCredentials_Response, error)
}

type declarativeInstanceLookup interface {
	Exists(ctx context.Context, environment, serviceName, resourceType string) (bool, error)
}

type runtimeInstanceLookup struct {
	runtimes container_runtime.RuntimeResolver
}

// SetDeclarativeResourceProvisioning wires the narrow AAS credential and task-engine
// dependencies used to auto-provision resources.yaml redis/clickhouse entries.
func (v *VervServicesServiceImpl) SetDeclarativeResourceProvisioning(
	tasks DeclarativeTaskEngine,
	redis DeclarativeRedisCredentials,
	clickhouse DeclarativeClickhouseCredentials,
) {
	v.resourceTasks = tasks
	v.redisResources = redis
	v.clickhouseResources = clickhouse
}

// provisionDeclarativeResources auto-provisions resources.yaml redis and clickhouse
// entries and injects their internal connection env into smerdRequest, per
// docs/product-rules/resources-provisioning.md. Any provisioning failure aborts
// before CreateNewDeploy is called.
func (v *VervServicesServiceImpl) provisionDeclarativeResources(
	ctx context.Context,
	req domain.CreateDeployFromVervonomiconReq,
	descriptor verv.Descriptor,
	smerdRequest *velez_api.CreateSmerd_Request,
) error {
	supported := supportedDeclarativeResources(descriptor.Resources)
	if len(supported) == 0 {
		return nil
	}

	if v.resourceTasks == nil || v.redisResources == nil || v.clickhouseResources == nil || v.instanceLookup == nil {
		return rerrors.Wrap(user_errors.New("declarative resource provisioner is not configured"), req.ServiceName)
	}

	appConfig, dataSourceHosts := v.readResourceMatreshka(ctx, req.ServiceName)

	smerdRequest.Env = maps.Clone(smerdRequest.GetEnv())

	if smerdRequest.Env == nil {
		smerdRequest.Env = make(map[string]string)
	}

	velezOwnedBound := false

	for _, resource := range supported {
		velezOwned, err := v.reconcileDeclarativeResource(
			ctx, req, resource, appConfig, dataSourceHosts, smerdRequest.GetEnv(),
		)
		if err != nil {
			return rerrors.Wrapf(err, "error reconciling %s resource %q", resource.Type, resource.Name)
		}

		if velezOwned {
			velezOwnedBound = true
		}
	}

	if velezOwnedBound {
		vervonomicon.BindEnvironmentNetwork(smerdRequest)
	}

	return nil
}

func (v *VervServicesServiceImpl) reconcileDeclarativeResource(
	ctx context.Context,
	req domain.CreateDeployFromVervonomiconReq,
	resource verv.Resource,
	appConfig matreshka.AppConfig,
	dataSourceHosts map[string]string,
	appEnv map[string]string,
) (bool, error) {
	bare := deterministicResourceBareName(req.ServiceName, resource.Name)

	serviceName, err := fullDeclarativeServiceName(resource.Type, bare)
	if err != nil {
		return false, rerrors.Wrap(err, "error computing declarative instance service name")
	}

	if isExternalAlreadyConnected(resource, dataSourceHosts, appEnv, appConfig) {
		logDeclarativeOutcome(ctx, req.ServiceName, resource, serviceName, outcomeExternalConnected)

		return false, nil
	}

	velezOwned, outcome, err := v.ensureDeclarativeInstance(ctx, req, resource, serviceName, bare)
	if err != nil {
		return false, rerrors.Wrap(err)
	}

	if !velezOwned {
		return false, nil
	}

	connectionEnv, err := v.declarativeConnectionEnv(ctx, resource.Type, serviceName)
	if err != nil {
		return false, rerrors.Wrap(err)
	}

	maps.Copy(appEnv, connectionEnv)
	v.upsertDeclarativeBinding(ctx, req.ServiceName, resource.Type, serviceName)

	logDeclarativeOutcome(ctx, req.ServiceName, resource, serviceName, outcome)

	return true, nil
}

func (v *VervServicesServiceImpl) ensureDeclarativeInstance(
	ctx context.Context,
	req domain.CreateDeployFromVervonomiconReq,
	resource verv.Resource,
	serviceName, bare string,
) (bool, string, error) {
	exists, err := v.instanceLookup.Exists(ctx, req.Environment, serviceName, resource.Type)
	if err != nil {
		return false, "", rerrors.Wrap(err, "error checking existing declarative instance")
	}

	if exists {
		return true, outcomeAlreadyConnected, nil
	}

	err = v.enqueueAndWaitResourceCreate(ctx, req, resource, serviceName, bare)
	if err != nil {
		return false, "", rerrors.Wrap(err)
	}

	exists, err = v.instanceLookup.Exists(ctx, req.Environment, serviceName, resource.Type)
	if err != nil {
		return false, "", rerrors.Wrap(err, "error verifying provisioned instance container")
	}

	if !exists {
		return false, "", rerrors.Wrap(
			user_errors.ErrDeployWatchClosed,
			"resource create task finished DONE but instance container was not found by label",
		)
	}

	return true, outcomeProvisioned, nil
}

func (v *VervServicesServiceImpl) enqueueAndWaitResourceCreate(
	ctx context.Context,
	req domain.CreateDeployFromVervonomiconReq,
	resource verv.Resource,
	serviceName, bare string,
) error {
	envName := req.Environment
	if envName == "" {
		envName = environments.DefaultEnvironmentName
	}

	var (
		entityID = serviceName
		action   string
		payload  any
	)

	switch resource.Type {
	case domain.RedisResourceType:
		action = jobs.CreateRedisInstanceAction

		createReq := &velez_api.CreateRedisInstance_Request{
			Name:            bare,
			Environment:     proto.String(envName),
			Box:             optionalNonEmptyString(resource.Box),
			IsPortPublished: nil,
			OwnerService:    proto.String(req.ServiceName),
		}

		payload = &velez_api.CreateRedisInstanceTaskPayload{Request: createReq}
	case domain.ClickhouseDescriptorName:
		action = jobs.CreateClickhouseInstanceAction

		adminUser := proto.String(domain.ClickhouseAdminUserDefault)
		createReq := &velez_api.CreateClickhouseInstance_Request{
			Name:            bare,
			Environment:     proto.String(envName),
			Box:             optionalNonEmptyString(resource.Box),
			AdminUsername:   adminUser,
			IsPortPublished: nil,
			OwnerService:    proto.String(req.ServiceName),
		}

		payload = &velez_api.CreateClickhouseInstanceTaskPayload{Request: createReq}
	default:
		return rerrors.Wrap(user_errors.New("unsupported declarative resource type"), resource.Type)
	}

	task, err := v.resourceTasks.EnqueueReplacing(ctx, entityID, action, payload)
	if err != nil {
		return rerrors.Wrap(err, "error enqueueing resource create task")
	}

	timeout := declarativeResourceProvisionTimeout
	if v.resourceProvisionTimeout > 0 {
		timeout = v.resourceProvisionTimeout
	}

	err = waitDeclarativeResourceTask(ctx, v.resourceTasks, entityID, action, task.ID, timeout)
	if err != nil {
		return rerrors.Wrap(err, "resource create task did not complete successfully")
	}

	return nil
}

func waitDeclarativeResourceTask(
	ctx context.Context,
	tasks DeclarativeTaskEngine,
	entityID, action string,
	taskID int64,
	timeout time.Duration,
) error {
	watchCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	for task := range tasks.WatchAfter(watchCtx, entityID, action, taskID-1) {
		if task.ID != taskID {
			continue
		}

		switch task.Status {
		case tasks_queries.VelezTaskStatusDONE:
			return nil
		case tasks_queries.VelezTaskStatusFAILED:
			return declarativeTaskFailedError(task, action)
		default:
		}
	}

	if watchCtx.Err() != nil {
		return rerrors.Wrap(watchCtx.Err(), "context ended while waiting for resource create task")
	}

	_, latestErr := tasks.Latest(ctx, entityID, action)
	if latestErr != nil {
		return rerrors.Wrap(latestErr, "error reading task after resource watch stream closed")
	}

	return rerrors.Wrap(user_errors.ErrDeployWatchClosed, "resource task watch closed before terminal status")
}

func declarativeTaskFailedError(task tasks_queries.VelezTask, action string) error {
	if task.Error.Valid && task.Error.String != "" {
		return rerrors.Wrapf(user_errors.ErrTaskFailed, "%s task failed: %s", action, task.Error.String)
	}

	return rerrors.Wrapf(user_errors.ErrTaskFailed, "%s task failed", action)
}

func (v *VervServicesServiceImpl) declarativeConnectionEnv(
	ctx context.Context, resourceType, serviceName string,
) (map[string]string, error) {
	switch resourceType {
	case domain.RedisResourceType:
		creds, err := v.redisResources.GetInstanceCredentials(ctx, serviceName)
		if err != nil {
			return nil, rerrors.Wrap(err, "error getting redis instance credentials")
		}

		return redisConnectionEnv(creds, serviceName)
	case domain.ClickhouseDescriptorName:
		creds, err := v.clickhouseResources.GetInstanceCredentials(ctx, serviceName)
		if err != nil {
			return nil, rerrors.Wrap(err, "error getting clickhouse instance credentials")
		}

		return clickhouseConnectionEnv(creds, serviceName)
	default:
		return nil, rerrors.Wrap(user_errors.New("unsupported declarative resource type"), resourceType)
	}
}

func redisConnectionEnv(
	creds *velez_api.GetRedisInstanceCredentials_Response, serviceName string,
) (map[string]string, error) {
	password := creds.GetAdminPassword()
	if password == "" {
		return nil, rerrors.Wrap(user_errors.ErrRedisPasswordNotFound, "redis credentials returned empty password")
	}

	endpoint := selectRedisInternalEndpoint(creds.GetCurrentMasterEndpoint(), creds.GetInternalEndpoint())
	host, port := parseRedisInternalEndpoint(endpoint, serviceName)

	env := map[string]string{
		redisEnvHostKey: host,
		redisEnvPortKey: port,
		redisEnvPwdKey:  password,
	}

	return env, nil
}

func selectRedisInternalEndpoint(masterEndpoint, internalEndpoint string) string {
	if masterEndpoint != "" && !isLoopbackOrLocalHost(endpointHost(masterEndpoint)) {
		return masterEndpoint
	}

	return internalEndpoint
}

func parseRedisInternalEndpoint(endpoint, fallbackHost string) (string, string) {
	defaultPort := strconv.Itoa(domain.RedisDefaultPort)

	endpoint = strings.TrimSpace(endpoint)

	host, portStr, splitErr := net.SplitHostPort(endpoint)
	if splitErr != nil {
		if strings.Contains(endpoint, "://") {
			parsed, urlErr := url.Parse(endpoint)
			if urlErr == nil && parsed.Hostname() != "" {
				host = parsed.Hostname()
				portStr = parsed.Port()
			}
		} else {
			host = strings.Trim(endpoint, "[]")
		}
	}

	if host == "" || isLoopbackOrLocalHost(host) {
		host = fallbackHost
	}

	port := defaultPort

	parsedPort, convErr := strconv.Atoi(portStr)
	if convErr == nil && parsedPort > 0 {
		port = strconv.Itoa(parsedPort)
	}

	return host, port
}

func clickhouseConnectionEnv(
	creds *velez_api.GetClickhouseInstanceCredentials_Response, serviceName string,
) (map[string]string, error) {
	password := creds.GetAdminPassword()
	if password == "" {
		return nil, rerrors.Wrap(
			user_errors.ErrClickhouseCredentialsNotFound,
			"clickhouse credentials returned empty password",
		)
	}

	username := creds.GetAdminUsername()
	if username == "" {
		username = domain.ClickhouseAdminUserDefault
	}

	env := map[string]string{
		clickhouseEnvURL:      clickhouseInternalURL(creds.GetInternalHttpUrl(), serviceName),
		clickhouseEnvUser:     username,
		clickhouseEnvPassword: password,
	}

	return env, nil
}

func clickhouseInternalURL(rawURL, serviceName string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(rawURL), "/")
	if trimmed != "" {
		parsed, err := url.Parse(trimmed)
		if err == nil && parsed.Scheme != "" && parsed.Host != "" && !isLoopbackOrLocalHost(parsed.Hostname()) {
			return parsed.Scheme + "://" + parsed.Host
		}
	}

	port := strconv.FormatUint(uint64(domain.ClickhouseHTTPPort), 10)

	return "http://" + net.JoinHostPort(serviceName, port)
}

func (v *VervServicesServiceImpl) upsertDeclarativeBinding(
	ctx context.Context, ownerService, resourceType, serviceName string,
) {
	serviceResources := v.dataStorage.ServiceResources()
	if serviceResources == nil {
		return
	}

	err := serviceResources.UpsertResource(ctx, ownerService, serviceName, resourceType)
	if err != nil {
		log.Ctx(ctx).Warn().
			Err(err).
			Str("service_name", ownerService).
			Str("resource_type", resourceType).
			Str("instance_service_name", serviceName).
			Msg("could not upsert declarative service resource binding, continuing deploy")
	}
}

func isExternalAlreadyConnected(
	resource verv.Resource,
	dataSourceHosts map[string]string,
	appEnv map[string]string,
	appConfig matreshka.AppConfig,
) bool {
	switch resource.Type {
	case domain.RedisResourceType:
		return vervonomicon.HasLiveConnection(resource.BindsTo, dataSourceHosts)
	case domain.ClickhouseDescriptorName:
		return hasExternalClickhouseURL(appEnv, appConfig)
	default:
		return false
	}
}

func hasExternalClickhouseURL(appEnv map[string]string, appConfig matreshka.AppConfig) bool {
	for _, key := range []string{clickhouseEnvURL, clickhouseEnvURLKey} {
		if isNonPlaceholderURL(appEnv[key]) {
			return true
		}
	}

	for _, variable := range appConfig.Environment {
		if variable == nil {
			continue
		}

		name := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(variable.Name)), "-", "_")
		if name == clickhouseEnvURLKey && isNonPlaceholderURL(variable.Value.String()) {
			return true
		}
	}

	return false
}

func isNonPlaceholderURL(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return false
	}

	host := endpointHost(trimmed)

	host = strings.ToLower(strings.Trim(host, "[]"))

	if host == "" || vervonomicon.IsPlaceholderHost(host) || host == "::1" {
		return false
	}

	return true
}

func endpointHost(endpoint string) string {
	trimmed := strings.TrimSpace(endpoint)

	host, _, splitErr := net.SplitHostPort(trimmed)
	if splitErr == nil {
		return host
	}

	if strings.Contains(trimmed, "://") {
		parsed, err := url.Parse(trimmed)
		if err == nil && parsed.Hostname() != "" {
			return parsed.Hostname()
		}
	}

	withoutScheme := strings.TrimPrefix(strings.TrimPrefix(trimmed, "http://"), "https://")
	withoutPath, _, _ := strings.Cut(withoutScheme, "/")
	beforeColon, _, _ := strings.Cut(withoutPath, ":")

	return beforeColon
}

func isLoopbackOrLocalHost(host string) bool {
	trimmed := strings.ToLower(strings.Trim(strings.TrimSpace(host), "[]"))
	if trimmed == "" {
		return false
	}

	if trimmed == "localhost" || trimmed == "0.0.0.0" || vervonomicon.IsPlaceholderHost(trimmed) {
		return true
	}

	ip := net.ParseIP(trimmed)

	return ip != nil && ip.IsLoopback()
}

func supportedDeclarativeResources(resources []verv.Resource) []verv.Resource {
	var out []verv.Resource

	for _, resource := range resources {
		if resource.Type == domain.RedisResourceType || resource.Type == domain.ClickhouseDescriptorName {
			out = append(out, resource)
		}
	}

	return out
}

func fullDeclarativeServiceName(resourceType, bare string) (string, error) {
	switch resourceType {
	case domain.RedisResourceType:
		serviceName, err := domain.RedisServiceName(bare)
		if err != nil {
			return "", rerrors.Wrap(err)
		}

		return serviceName, nil
	case domain.ClickhouseDescriptorName:
		_, serviceName, err := domain.NormalizeClickhouseName(bare)
		if err != nil {
			return "", rerrors.Wrap(err)
		}

		return serviceName, nil
	default:
		return "", rerrors.Wrap(user_errors.New("unsupported declarative resource type"), resourceType)
	}
}

func deterministicResourceBareName(ownerServiceName, resourceName string) string {
	sum := sha256.Sum256([]byte(ownerServiceName + "\x00" + resourceName))
	suffix := "-" + hex.EncodeToString(sum[:bareInstanceHashBytes])

	stem := joinResourceSlugs(
		slugResourceNamePart(ownerServiceName),
		slugResourceNamePart(resourceName),
	)

	maxStemLen := bareInstanceNameMaxLen - len(suffix)
	if len(stem) > maxStemLen {
		stem = strings.TrimRight(stem[:maxStemLen], "-")
	}

	if stem == "" {
		stem = bareInstanceFallbackSlug
	}

	return stem + suffix
}

func joinResourceSlugs(appSlug, resSlug string) string {
	switch {
	case appSlug != "" && resSlug != "":
		return appSlug + "-" + resSlug
	case appSlug != "":
		return appSlug
	case resSlug != "":
		return resSlug
	default:
		return bareInstanceFallbackSlug
	}
}

func slugResourceNamePart(s string) string {
	var builder strings.Builder

	builder.Grow(len(s))

	prevDash := false

	for _, r := range strings.ToLower(s) {
		isAlphaNum := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		if isAlphaNum {
			builder.WriteByte(byte(r))

			prevDash = false

			continue
		}

		if builder.Len() > 0 && !prevDash {
			builder.WriteByte('-')

			prevDash = true
		}
	}

	return strings.TrimRight(builder.String(), "-")
}

func optionalNonEmptyString(s string) *string {
	if s == "" {
		return nil
	}

	return proto.String(s)
}

func logDeclarativeOutcome(
	ctx context.Context, ownerService string, resource verv.Resource, serviceName, outcome string,
) {
	log.Ctx(ctx).Info().
		Str("service_name", ownerService).
		Str("resource_name", resource.Name).
		Str("resource_type", resource.Type).
		Str("instance_service_name", serviceName).
		Str("outcome", outcome).
		Msg("vervonomicon resource provisioning outcome")
}

func (l *runtimeInstanceLookup) Exists(
	ctx context.Context, environment, serviceName, resourceType string,
) (bool, error) {
	if l.runtimes == nil {
		return false, rerrors.Wrap(user_errors.New("runtime resolver is unavailable for resource lookup"))
	}

	rt, err := l.runtimes.Runtime(ctx, environment)
	if err != nil {
		return false, rerrors.Wrap(err, "error resolving runtime for resource lookup")
	}

	listReq := &velez_api.ListSmerds_Request{
		Environment: environment,
		Label:       map[string]string{labels.VervServiceLabel: serviceName},
	}

	summaries, err := rt.ListContainers(ctx, listReq)
	if err != nil {
		return false, rerrors.Wrap(err, "error listing containers by exact service label")
	}

	for _, summary := range summaries {
		if isResourceRootContainer(summary.Labels, serviceName, resourceType) {
			return true, nil
		}
	}

	return false, nil
}

func isResourceRootContainer(containerLabels map[string]string, serviceName, resourceType string) bool {
	if containerLabels[labels.VervServiceLabel] != serviceName || serviceName == "" {
		return false
	}

	switch resourceType {
	case domain.RedisResourceType:
		return containerLabels[labels.RedisInstanceLabel] != "" &&
			containerLabels[labels.RedisSentinelLabel] == "" &&
			containerLabels[labels.Sidecar] != sidecarLabelEnabled
	case domain.ClickhouseDescriptorName:
		return domain.IsClickhouseContainer(containerLabels, serviceName)
	default:
		return false
	}
}
