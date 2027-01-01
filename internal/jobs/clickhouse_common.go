package jobs

import (
	"context"
	"maps"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/clickhouse"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/clients/node_clients/docker/dockerutils/parser"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon/builtin"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage/environments"
)

const (
	CreateClickhouseInstanceAction = "create_clickhouse_instance"
	AddClickhouseNodeAction        = "add_clickhouse_node"
	DropClickhouseInstanceAction   = "drop_clickhouse_instance"

	clickhouseAdminUserDefault     = domain.ClickhouseAdminUserDefault
	clickhouseRunningState         = "running"
	clickhouseAdminPasswordBytes   = 24
	clickhouseConfigFileMode       = 0o644
	clickhouseHealthTimeout        = 180 * time.Second
	clickhouseDDLTimeout           = 180 * time.Second
	clickhouseKeeperJoinTimeout    = 120 * time.Second
	clickhousePollInterval         = 2 * time.Second
	clickhouseStagingConfigPath    = "/tmp/velez-clickhouse-staging.xml"
	clickhouseNextConfigPath       = domain.ClickhouseConfigDir + "/velez.next"
	clickhouseKeeperModeStandalone = "standalone"
	clickhouseKeeperModeLeader     = "leader"
	clickhouseKeeperModeFollower   = "follower"
)

type createClickhouseBaselineAccessor struct {
	payload *velez_api.CreateClickhouseInstanceTaskPayload
}

func (a createClickhouseBaselineAccessor) GetDeployBaselineTaskId() int64 {
	return a.payload.GetDeployBaselineTaskId()
}

func (a createClickhouseBaselineAccessor) HasDeployBaselineTaskId() bool {
	return a.payload.DeployBaselineTaskId != nil
}

func (a createClickhouseBaselineAccessor) SetDeployBaselineTaskId(v int64) {
	a.payload.DeployBaselineTaskId = &v
}

type addClickhouseBaselineAccessor struct {
	payload *velez_api.AddClickhouseNodeTaskPayload
}

func (a addClickhouseBaselineAccessor) GetDeployBaselineTaskId() int64 {
	return a.payload.GetDeployBaselineTaskId()
}

func (a addClickhouseBaselineAccessor) HasDeployBaselineTaskId() bool {
	return a.payload.DeployBaselineTaskId != nil
}

func (a addClickhouseBaselineAccessor) SetDeployBaselineTaskId(v int64) {
	a.payload.DeployBaselineTaskId = &v
}

func clickhouseEnvironmentOrDefault(environment string) string {
	if strings.TrimSpace(environment) == "" {
		return environments.DefaultEnvironmentName
	}

	return environment
}

func clickhouseCredentialsEnv(user, password string) map[string]string {
	return map[string]string{
		domain.ClickhouseEnvUser:             user,
		domain.ClickhouseEnvPassword:         password,
		domain.ClickhouseEnvAccessManagement: "1",
	}
}

func clickhouseMemberForEndpoints(
	keeperId, shard uint32, replica, host string, nativePort, interserverPort, keeperPort, raftPort uint16,
	raftHost string,
) clickhouse.Member {
	if replica == "" {
		replica = host
	}

	if nativePort == 0 {
		nativePort = uint16(domain.ClickhouseNativePort)
	}

	if interserverPort == 0 {
		interserverPort = uint16(domain.ClickhouseInterserverPort)
	}

	if keeperPort == 0 {
		keeperPort = uint16(domain.ClickhouseKeeperClientPort)
	}

	if raftPort == 0 {
		raftPort = uint16(domain.ClickhouseRaftPort)
	}

	if raftHost == "" {
		raftHost = host
	}

	return clickhouse.Member{
		KeeperId:        keeperId,
		Shard:           shard,
		Replica:         replica,
		Host:            host,
		NativePort:      nativePort,
		InterserverPort: interserverPort,
		KeeperHost:      host,
		KeeperPort:      keeperPort,
		RaftHost:        raftHost,
		RaftPort:        raftPort,
	}
}

func clickhouseMemberFromSummary(summary container.Summary) clickhouse.Member {
	lbl := summary.Labels
	serviceName := lbl[labels.VervServiceLabel]
	keeperId := domain.ClickhouseKeeperIdFromLabels(lbl)
	shard := domain.ClickhouseShardFromLabels(lbl)
	replica := lbl[labels.ClickhouseReplicaLabel]

	if replica == "" {
		replica = serviceName
	}

	reachableHost := lbl[labels.ClickhouseReachableHostLabel]
	if reachableHost == "" {
		return clickhouseMemberForEndpoints(
			keeperId, shard, replica, serviceName,
			uint16(domain.ClickhouseNativePort), uint16(domain.ClickhouseInterserverPort),
			uint16(domain.ClickhouseKeeperClientPort), uint16(domain.ClickhouseRaftPort), serviceName,
		)
	}

	return clickhouseMemberForEndpoints(
		keeperId, shard, replica, reachableHost,
		uint16(publishedHostPort(summary, domain.ClickhouseNativePort)),
		uint16(publishedHostPort(summary, domain.ClickhouseInterserverPort)),
		uint16(domain.ClickhouseKeeperClientPort),
		uint16(publishedHostPort(summary, domain.ClickhouseRaftPort)),
		reachableHost,
	)
}

// mergeClickhouseMembers merges additions by replica identity and keeper id, deduplicated and sorted.
func mergeClickhouseMembers(existing []clickhouse.Member, additions ...clickhouse.Member) []clickhouse.Member {
	byKey := make(map[string]clickhouse.Member, len(existing)+len(additions))
	for _, member := range append(append([]clickhouse.Member(nil), existing...), additions...) {
		key := member.Replica
		if key == "" {
			key = strconv.FormatUint(uint64(member.KeeperId), 10)
		}

		delete(byKey, keyForKeeperId(byKey, member.KeeperId))

		byKey[key] = member
	}

	out := make([]clickhouse.Member, 0, len(byKey))
	for _, member := range byKey {
		out = append(out, member)
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Shard != out[j].Shard {
			return out[i].Shard < out[j].Shard
		}

		return out[i].KeeperId < out[j].KeeperId
	})

	return out
}

func keyForKeeperId(byKey map[string]clickhouse.Member, keeperId uint32) string {
	for key, member := range byKey {
		if member.KeeperId == keeperId {
			return key
		}
	}

	return ""
}

func publishedHostPort(summary container.Summary, privatePort uint32) uint32 {
	for _, port := range summary.Ports {
		if port.PrivatePort == uint16(privatePort) && port.PublicPort != 0 && port.Type == "tcp" {
			return uint32(port.PublicPort)
		}
	}

	return privatePort
}

func findLocalClickhouseContainer(
	ctx context.Context, rt container_runtime.ContainerRuntime, env, serviceName string,
) (container.Summary, error) {
	labelFilter := map[string]string{labels.VervServiceLabel: serviceName}
	listReq := &velez_api.ListSmerds_Request{Environment: env, Label: labelFilter}

	containers, err := rt.ListContainers(ctx, listReq)
	if err != nil {
		return container.Summary{}, rerrors.Wrap(err, "list containers for clickhouse service")
	}

	var found *container.Summary

	for i := range containers {
		summary := containers[i]
		if !domain.IsClickhouseContainer(summary.Labels, serviceName) {
			continue
		}

		if summary.State == clickhouseRunningState {
			return summary, nil
		}

		if found == nil {
			copyOfSummary := summary

			found = &copyOfSummary
		}
	}

	if found != nil {
		return *found, nil
	}

	return container.Summary{}, rerrors.Wrap(user_errors.ErrClickhouseInstanceNotFound)
}

func listLocalGroupContainers(
	ctx context.Context, rt container_runtime.ContainerRuntime, env, group string,
) ([]container.Summary, error) {
	listReq := &velez_api.ListSmerds_Request{Environment: env}

	containers, err := rt.ListContainers(ctx, listReq)
	if err != nil {
		return nil, rerrors.Wrap(err, "list environment containers for clickhouse group")
	}

	out := make([]container.Summary, 0)

	for _, summary := range containers {
		lbl := summary.Labels
		if lbl[labels.ClickhouseInstanceLabel] == "" || lbl[labels.Sidecar] == "true" {
			continue
		}

		if domain.ClickhouseGroupFromLabels(lbl) == group {
			out = append(out, summary)
		}
	}

	sort.Slice(out, func(i, j int) bool {
		return out[i].Labels[labels.VervServiceLabel] < out[j].Labels[labels.VervServiceLabel]
	})

	return out, nil
}

func membersFromSummaries(summaries []container.Summary) []clickhouse.Member {
	members := make([]clickhouse.Member, 0, len(summaries))
	for _, summary := range summaries {
		members = append(members, clickhouseMemberFromSummary(summary))
	}

	return members
}

func applyClickhouseConfigLive(
	ctx context.Context, rt container_runtime.ContainerRuntime, containerID, user, password string, xmlData []byte,
) error {
	err := rt.CopyToContainer(ctx, containerID, clickhouseStagingConfigPath, xmlData, clickhouseConfigFileMode)
	if err != nil {
		return rerrors.Wrap(err, "copy clickhouse config staging file")
	}

	installCmd := []string{
		"sh", "-c", `cp "$1" "$2" && mv -f "$2" "$3"`, "velez-config",
		clickhouseStagingConfigPath, clickhouseNextConfigPath, domain.ClickhouseConfigPath,
	}

	err = runExecChecked(ctx, rt, containerID, installCmd)
	if err != nil {
		return rerrors.Wrap(err, "install clickhouse config atomically")
	}

	client := clickhouse.NewExecClient(rt, containerID, user, password)

	_, err = client.Query(ctx, "SYSTEM RELOAD CONFIG")
	if err != nil {
		return rerrors.Wrap(err, "reload clickhouse config")
	}

	return nil
}

func runExecChecked(
	ctx context.Context, rt container_runtime.ContainerRuntime, containerID string, cmd []string,
) error {
	opts := container.ExecOptions{Cmd: cmd, AttachStdout: true, AttachStderr: true}

	_, code, err := rt.Exec(ctx, containerID, opts)
	if err != nil {
		return rerrors.Wrap(err, "exec command in container")
	}

	if code != 0 {
		return rerrors.Wrap(user_errors.ClickhouseExitError(code))
	}

	return nil
}

func findKeeperLeaderClient(
	ctx context.Context, rt container_runtime.ContainerRuntime, containers []container.Summary, user, password string,
) (*clickhouse.Client, error) {
	for _, summary := range containers {
		if summary.State != clickhouseRunningState {
			continue
		}

		client := clickhouse.NewExecClient(rt, summary.ID, user, password)

		mode, err := client.KeeperMode(ctx)
		if err != nil {
			continue
		}

		if strings.EqualFold(mode, clickhouseKeeperModeLeader) || strings.EqualFold(mode, clickhouseKeeperModeStandalone) {
			return client, nil
		}
	}

	return nil, rerrors.Wrap(user_errors.ErrClickhouseKeeperUnavailable)
}

func probeClickhouseReady(ctx context.Context, client *clickhouse.Client) error {
	err := client.Ping(ctx)
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = client.KeeperReady(ctx)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func syncReplicaDatabases(
	ctx context.Context, source, target *clickhouse.Client, timeout time.Duration,
) error {
	infos, err := source.ListDatabaseInfo(ctx)
	if err != nil {
		return rerrors.Wrap(err, "list source clickhouse databases for replica sync")
	}

	for _, info := range infos {
		if !domain.IsClickhouseListedDatabase(info.Name, info.TableCount) {
			continue
		}

		err = syncOneClickhouseDatabase(ctx, source, target, info)
		if err != nil {
			return rerrors.Wrap(err)
		}
	}

	return waitClickhouseReplicationActive(ctx, target, timeout)
}

func syncOneClickhouseDatabase(
	ctx context.Context, source, target *clickhouse.Client, info clickhouse.DatabaseInfo,
) error {
	if info.Engine == "Replicated" {
		showCreate, err := source.ShowCreateDatabase(ctx, info.Name)
		if err != nil {
			return rerrors.Wrap(err)
		}

		ddl, err := clickhouse.NormalizeReplicatedDatabaseDDL(info.Name, showCreate)
		if err != nil {
			return rerrors.Wrap(err)
		}

		_, err = target.Query(ctx, ddl)
		if err != nil {
			return rerrors.Wrap(err, "create replicated database on new replica")
		}

		return nil
	}

	err := target.CreateDatabase(ctx, info.Name, false)
	if err != nil {
		return rerrors.Wrap(err)
	}

	tables, err := source.ReplicatedMergeTreeTables(ctx, info.Name)
	if err != nil {
		return rerrors.Wrap(err)
	}

	for _, table := range tables {
		showCreate, showErr := source.ShowCreateTable(ctx, info.Name, table)
		if showErr != nil {
			return rerrors.Wrap(showErr)
		}

		ddl, ddlErr := clickhouse.AddIfNotExistsDDL(showCreate)
		if ddlErr != nil {
			return rerrors.Wrap(ddlErr)
		}

		_, queryErr := target.Query(ctx, ddl)
		if queryErr != nil {
			return rerrors.Wrap(queryErr, "create replicated merge tree table on new replica")
		}
	}

	return nil
}

func waitClickhouseReplicationActive(ctx context.Context, target *clickhouse.Client, timeout time.Duration) error {
	waitCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	ticker := time.NewTicker(clickhousePollInterval)
	defer ticker.Stop()

	for {
		readonly, queryErr := target.Query(ctx, "SELECT count() AS n FROM system.replicas WHERE is_readonly != 0")
		if queryErr == nil && len(readonly) > 0 && clickhouse.Uint64Value(readonly[0], "n") == 0 {
			queued, queueErr := target.Query(ctx, "SELECT count() AS n FROM system.replication_queue")
			if queueErr == nil && len(queued) > 0 && clickhouse.Uint64Value(queued[0], "n") == 0 {
				return nil
			}
		}

		select {
		case <-waitCtx.Done():
			return rerrors.Wrap(user_errors.ErrClickhouseDDLUnsupported, "replication sync timeout on new replica")
		case <-ticker.C:
		}
	}
}

func clickhouseContainerEnv(
	ctx context.Context, rt container_runtime.ContainerRuntime, summary container.Summary,
) (map[string]string, error) {
	info, found, err := rt.Inspect(ctx, summary.ID)
	if err != nil {
		return nil, rerrors.Wrap(err, "inspect clickhouse container")
	}

	if !found || info.Config == nil {
		return map[string]string{}, nil
	}

	envMap := parser.ToDockerEnv(info.Config.Env)

	return envMap, nil
}

func resolveClickhouseDeployRequest(
	ctx context.Context,
	boxes vervonomicon.BoxLookup,
	environment, box, serviceName string,
	hostPorts map[int]uint32,
	volumeName string,
) (verv.Descriptor, *velez_api.CreateSmerd_Request, error) {
	files, err := builtin.Read(domain.ClickhouseDescriptorName)
	if err != nil {
		return verv.Descriptor{}, nil, rerrors.Wrap(err)
	}

	descriptor, err := vervonomicon.MergeEnvironment(files, environment)
	if err != nil {
		return verv.Descriptor{}, nil, rerrors.Wrap(err, "merge clickhouse builtin environment")
	}

	descriptor.Source = verv.SourceKindBuiltin
	if box != "" {
		descriptor.Deployment.App.Box = box
	}

	ports := make([]verv.Port, 0, len(hostPorts))
	for port, hostPort := range hostPorts {
		p := verv.Port{Port: port, Protocol: verv.ProtocolTcp, ExposeTo: int(hostPort)}

		ports = append(ports, p)
	}

	sort.Slice(ports, func(i, j int) bool { return ports[i].Port < ports[j].Port })

	descriptor.Deployment.App.Ports = ports

	renameDescriptorVolumes(&descriptor, map[string]string{domain.ClickhouseDataVolumeName: volumeName})

	resolver := vervonomicon.NewBoxResolver(boxes)

	smerdRequest, err := resolver.ResolveRequest(ctx, descriptor, environment, "")
	if err != nil {
		return verv.Descriptor{}, nil, rerrors.Wrap(err, "resolve clickhouse deploy request")
	}

	smerdRequest.Name = serviceName
	smerdRequest.Environment = environment
	smerdRequest.UseImagePorts = false

	settingPorts := make([]*velez_api.Port, 0, len(ports))
	for _, port := range ports {
		exposed := uint32(port.ExposeTo)
		settingPort := &velez_api.Port{
			ServicePortNumber: uint32(port.Port),
			Protocol:          velez_api.Port_tcp,
			ExposedTo:         &exposed,
		}

		settingPorts = append(settingPorts, settingPort)
	}

	if smerdRequest.GetSettings() == nil {
		smerdRequest.Settings = &velez_api.Container_Settings{}
	}

	smerdRequest.Settings.Ports = settingPorts
	vervonomicon.BindEnvironmentNetwork(smerdRequest)

	return descriptor, smerdRequest, nil
}

type clickhouseDeployParams struct {
	boxes             vervonomicon.BoxLookup
	configResolver    service.ServiceConfigResolver
	vervServices      service.VervServicesService
	engine            Engine
	baseline          deployBaselineAccessor
	environment       string
	serviceName       string
	displayName       string
	box               string
	adminUser         string
	password          string
	containerLabels   map[string]string
	self              clickhouse.Member
	members           []clickhouse.Member
	hostPorts         map[int]uint32
	portReservationId string
}

func runClickhouseDeploy(ctx context.Context, params clickhouseDeployParams) error {
	volumeName := domain.ClickhouseDataVolumeNameFor(params.serviceName)

	descriptor, smerdRequest, err := resolveClickhouseDeployRequest(
		ctx, params.boxes, params.environment, params.box, params.serviceName, params.hostPorts, volumeName,
	)
	if err != nil {
		return rerrors.Wrap(err)
	}

	if smerdRequest.Labels == nil {
		smerdRequest.Labels = make(map[string]string, len(params.containerLabels))
	}

	maps.Copy(smerdRequest.GetLabels(), params.containerLabels)

	xmlData, err := clickhouse.RenderConfig(params.self, params.members, params.adminUser, params.password)
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = params.configResolver.WriteFile(ctx, smerdRequest, domain.ClickhouseConfigPath, xmlData)
	if err != nil {
		return rerrors.Wrap(err, "write clickhouse xml config to deploy request")
	}

	setRequestEnv(smerdRequest, clickhouseCredentialsEnv(params.adminUser, params.password))

	err = recordDeployBaseline(ctx, params.engine, params.baseline, SmerdEntityID(params.environment, params.serviceName))
	if err != nil {
		return rerrors.Wrap(err)
	}

	deploy := domain.CreateDeployReq{
		ServiceName:    params.serviceName,
		DisplayName:    params.displayName,
		VervDescriptor: &descriptor,
		LaunchSmerd: domain.LaunchSmerd{
			CreateSmerd_Request: smerdRequest,
			PortReservationId:   params.portReservationId,
		},
	}

	err = params.vervServices.CreateNewDeploy(ctx, deploy)
	if err != nil {
		return rerrors.Wrap(err, "schedule clickhouse deploy")
	}

	return nil
}

func waitLocalClickhouseServiceReady(
	ctx context.Context, rt container_runtime.ContainerRuntime, env, serviceName, user, password string,
	timeout time.Duration,
) error {
	waitCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	ticker := time.NewTicker(clickhousePollInterval)
	defer ticker.Stop()

	for {
		summary, err := findLocalClickhouseContainer(waitCtx, rt, env, serviceName)
		if err == nil {
			client := clickhouse.NewExecClient(rt, summary.ID, user, password)

			probeErr := probeClickhouseReady(waitCtx, client)
			if probeErr == nil {
				return nil
			}
		}

		select {
		case <-waitCtx.Done():
			return rerrors.Wrap(user_errors.ErrClickhouseKeeperUnavailable, "wait clickhouse service ready timeout")
		case <-ticker.C:
		}
	}
}
