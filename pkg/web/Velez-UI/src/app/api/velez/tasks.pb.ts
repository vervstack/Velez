/* eslint-disable */
// @ts-nocheck

/**
 * This file is a generated Typescript file for GRPC Gateway, DO NOT MODIFY
 */

import * as VelezApiClickhouseApi from "./clickhouse_api.pb";
import * as VelezApiContainerRegistryApi from "./container_registry_api.pb";
import * as VelezApiControlPlaneApi from "./control_plane_api.pb";
import * as VelezApiCouchdbApi from "./couchdb_api.pb";
import * as VelezApiDindApi from "./dind_api.pb";
import * as fm from "./fetch.pb";
import * as GoogleProtobufTimestamp from "./google/protobuf/timestamp.pb";
import * as VelezApiGrafanaApi from "./grafana_api.pb";
import * as VelezApiHaproxyApi from "./haproxy_api.pb";
import * as VelezApiKafkaApi from "./kafka_api.pb";
import * as VelezApiLokiApi from "./loki_api.pb";
import * as VelezApiPgaasApi from "./pgaas_api.pb";
import * as VelezApiRedisApi from "./redis_api.pb";
import * as VelezApiRunnersApi from "./runners_api.pb";
import * as VelezApiS3Api from "./s3_api.pb";
import * as VelezApiTempoApi from "./tempo_api.pb";
import * as VelezApiVelezApi from "./velez_api.pb";
import * as VelezApiVelezCommon from "./velez_common.pb";
import * as VelezApiVictoriaMetricsApi from "./victoria_metrics_api.pb";
import * as VelezApiWebserverApi from "./webserver_api.pb";


export enum ContainerIsolation {
  CONTAINER_ISOLATION_UNSPECIFIED = "CONTAINER_ISOLATION_UNSPECIFIED",
  CONTAINER_ISOLATION_SYSBOX = "CONTAINER_ISOLATION_SYSBOX",
  CONTAINER_ISOLATION_PRIVILEGED = "CONTAINER_ISOLATION_PRIVILEGED",
}

export enum TaskStatusStatus {
  UNKNOWN = "UNKNOWN",
  PENDING = "PENDING",
  RUNNING = "RUNNING",
  DONE = "DONE",
  FAILED = "FAILED",
}

export type DismissTaskRequest = {
  entityId?: string;
  action?: string;
};

export type DismissTaskResponse = Record<string, never>;

export type DismissTask = Record<string, never>;

export type WatchTaskRequest = {
  entityId?: string;
  action?: string;
};

export type WatchTask = Record<string, never>;

export type WatchServiceUpgradeRequest = {
  serviceName?: string;
};

export type WatchServiceUpgrade = Record<string, never>;

export type TaskStatusJobStatus = {
  name?: string;
  status?: TaskStatusStatus;
};

export type TaskStatus = {
  status?: TaskStatusStatus;
  error?: string;
  updatedAt?: GoogleProtobufTimestamp.Timestamp;
  taskId?: string;
  jobs?: TaskStatusJobStatus[];
  containerId?: string;
  publishedPort?: number;
};

export type CreateSmerdTaskPayload = {
  request?: VelezApiVelezApi.CreateSmerdRequest;
  imageId?: string;
  containerId?: string;
  imageLabels?: Record<string, string>;
  imageTags?: string[];
  imageExposedPorts?: string[];
  pathToFiles?: Record<string, Uint8Array>;
  allowDockerSocket?: boolean;
  isolation?: ContainerIsolation;
  portReservationId?: string;
};

export type CreateServiceTaskPayload = {
  name?: string;
};

export type CreateDmsInstanceTaskPayload = {
  name?: string;
  engineType?: string;
  environment?: string;
};

export type DropDmsInstanceTaskPayload = {
  name?: string;
};

export type AssembleConfigTaskPayload = {
  serviceName?: string;
  imageName?: string;
  imageLabels?: Record<string, string>;
  imageTags?: string[];
  containerId?: string;
  configName?: string;
  configVersion?: string;
  confType?: string;
  configFormat?: VelezApiVelezCommon.ConfigFormat;
  contentRaw?: Uint8Array;
  content?: Uint8Array;
};

export type CopyToVolumeTaskPayload = {
  volumeName?: string;
  pathToFiles?: Record<string, Uint8Array>;
  containerId?: string;
};

export type ConnectServiceToVpnTaskPayload = {
  serviceName?: string;
  namespaceId?: string;
  clientKey?: string;
  loginServerUrl?: string;
  containerId?: string;
  hostname?: string;
  resolveServiceContainer?: boolean;
  networkId?: string;
  nodeName?: string;
};

export type EnableStatefullTaskPayload = {
  request?: VelezApiControlPlaneApi.EnableStatefullCluster;
  rootPwd?: string;
  userPwd?: string;
  containerId?: string;
  rootDsn?: string;
};

export type DropSmerdTaskPayload = {
  request?: VelezApiVelezApi.DropSmerdRequest;
  failed?: VelezApiVelezApi.DropSmerdResponseError[];
  successful?: string[];
};

export type UpgradeSmerdTaskPayloadPortsOverride = {
  ports?: VelezApiVelezCommon.Port[];
};

export type UpgradeSmerdTaskPayloadVolumesOverride = {
  volumes?: VelezApiVelezCommon.Volume[];
  bindMounts?: VelezApiVelezCommon.BindMount[];
};

export type UpgradeSmerdTaskPayload = {
  upgradeRequest?: VelezApiVelezApi.UpgradeSmerdRequest;
  request?: VelezApiVelezApi.CreateSmerdRequest;
  oldContainerId?: string;
  imageLabels?: Record<string, string>;
  imageTags?: string[];
  containerId?: string;
  allowDockerSocket?: boolean;
  extraLabels?: Record<string, string>;
  stopOldFirst?: boolean;
  portsOverride?: UpgradeSmerdTaskPayloadPortsOverride;
  volumesOverride?: UpgradeSmerdTaskPayloadVolumesOverride;
  extraEnv?: Record<string, string>;
  sidecarContainerNames?: string[];
  isSidecarsSkipped?: boolean;
  isOldContainerKept?: boolean;
  isolation?: ContainerIsolation;
  extraNetworks?: VelezApiVelezCommon.NetworkBind[];
  removedEnv?: string[];
  removedLabels?: string[];
  recreateSource?: Uint8Array;
  commandOverride?: string;
  removedNetworks?: string[];
};

export type RegisterContainerTaskPayload = {
  containerId?: string;
  environment?: string;
  serviceName?: string;
  containerName?: string;
  imageName?: string;
  serviceId?: string;
  bindMountLinks?: VelezApiVelezApi.RegisterContainerRequestBindMountLink[];
  keepPortMapping?: boolean;
  ports?: VelezApiVelezCommon.Port[];
  pattern?: VelezApiVelezCommon.ServicePattern;
  pgSuperuser?: string;
  pgPendingSecretOwner?: string;
  runnerProvider?: VelezApiRunnersApi.RunnerProvider;
  runnerScope?: VelezApiRunnersApi.RunnerScope;
  runnerTarget?: string;
  runnerBaseUrl?: string;
  runnerLabels?: string[];
  runnerDockerImage?: string;
  runnerConcurrent?: number;
  runnerPendingSecretOwner?: string;
  registryUsername?: string;
  registryPendingSecretOwner?: string;
  sidecarContainerNames?: string[];
  isRootRegistered?: boolean;
  isSidecar?: boolean;
  imageTag?: string;
  rootContainerId?: string;
  rootContainerName?: string;
  previousRootContainerId?: string;
  previousRootContainerName?: string;
  switchedServiceContainerId?: string;
  isElevatedAccessAllowed?: boolean;
  s3InstanceName?: string;
  garagePendingSecretOwner?: string;
  couchdbAdminUsername?: string;
  onboardPreviewSecretOwner?: string;
  isOnboardOptionsRecorded?: boolean;
  isOnboardCluster?: boolean;
  isOnboardKeepingPorts?: boolean;
  targetImage?: string;
  replaceRootPorts?: boolean;
  redisInstanceName?: string;
  redisPendingSecretOwner?: string;
  clickhouseInstanceName?: string;
  clickhouseAdminUsername?: string;
  clickhousePendingSecretOwner?: string;
  kafkaInstanceName?: string;
};

export type CreateRegistryInstanceTaskPayload = {
  request?: VelezApiContainerRegistryApi.CreateRegistryInstanceRequest;
  username?: string;
  password?: string;
  containerId?: string;
  exposedPort?: number;
  uiExposedPort?: number;
  s3BucketId?: string;
  s3AccessKeyId?: string;
  deployBaselineTaskId?: string;
  portReservationId?: string;
};

export type CreateDindTaskPayload = {
  request?: VelezApiDindApi.CreateDindRequest;
  networkName?: string;
  address?: string;
};

export type CreatePgInstanceTaskPayload = {
  request?: VelezApiPgaasApi.CreatePgInstanceRequest;
  deployBaselineTaskId?: string;
};

export type ReplicatePgDatabaseTaskPayload = {
  sourceInstanceId?: string;
  sourceHost?: string;
  sourcePort?: number;
  sourceUser?: string;
  sourcePassword?: string;
  sourceDbName?: string;
  targetInstanceId?: string;
  targetHost?: string;
  targetPort?: number;
  targetUser?: string;
  targetPassword?: string;
};

export type CreateS3InstanceTaskPayload = {
  request?: VelezApiS3Api.CreateS3InstanceRequest;
  exposedPort?: number;
  adminExposedPort?: number;
  webUiExposedPort?: number;
  nodeId?: string;
  deployBaselineTaskId?: string;
  portReservationId?: string;
};

export type CreateRunnerTaskPayload = {
  request?: VelezApiRunnersApi.CreateRunnerRequest;
  registrationToken?: string;
  deployBaselineTaskId?: string;
  gitlabRunnerId?: string;
};

export type ReregisterRunnerTaskPayload = {
  request?: VelezApiRunnersApi.ReregisterRunnerRequest;
};

export type CreateCouchdbInstanceTaskPayload = {
  request?: VelezApiCouchdbApi.CreateCouchdbInstanceRequest;
  deployBaselineTaskId?: string;
  portReservationId?: string;
  exposedPort?: number;
};

export type DropCouchdbInstanceTaskPayload = {
  name?: string;
};

export type DropPgInstanceTaskPayload = {
  name?: string;
};

export type EnablePgReplicationTaskPayload = {
  instanceName?: string;
  restartNeeded?: boolean;
  applied?: boolean;
};

export type SetupPgReplicationTaskPayload = {
  sourceInstance?: string;
  targetInstance?: string;
  useSlot?: boolean;
  mode?: string;
  slotName?: string;
  operationId?: string;
  targetContainerId?: string;
  slotCreated?: boolean;
};

export type ChangePgMasterTaskPayload = {
  balancerInstance?: string;
  newMasterInstance?: string;
  oldMasterInstance?: string;
  strategy?: string;
  environment?: string;
  balancerContainerId?: string;
  balancerPort?: number;
  newMasterContainerId?: string;
  oldMasterContainerId?: string;
  operationId?: string;
};

export type DropS3InstanceTaskPayload = {
  name?: string;
  isDetach?: boolean;
  environment?: string;
  garageContainerId?: string;
  boundServiceId?: string;
};

export type DropRegistryInstanceTaskPayload = {
  name?: string;
};

export type DropRunnerTaskPayload = {
  name?: string;
};

export type DropDindTaskPayload = {
  name?: string;
};

export type SetRunnerBuildkitTaskPayload = {
  request?: VelezApiRunnersApi.SetRunnerBuildkitRequest;
  isWaitingForRedeploy?: boolean;
};

export type CreateHaproxyInstanceTaskPayload = {
  request?: VelezApiHaproxyApi.CreateHaproxyInstanceRequest;
  deployBaselineTaskId?: string;
  portReservationId?: string;
  exposedPort?: number;
};

export type BootstrapVcnSidecarTaskPayload = {
  request?: VelezApiHaproxyApi.BootstrapVcnSidecarRequest;
  containerId?: string;
  portReservationId?: string;
  publishedPort?: number;
  resolvedPorts?: VelezApiVelezCommon.Port[];
};

export type SelectHaproxyMasterTaskPayload = {
  request?: VelezApiHaproxyApi.SelectHaproxyMasterRequest;
  environment?: string;
  containerId?: string;
  port?: number;
  engine?: VelezApiHaproxyApi.HaproxyEngine;
};

export type DropHaproxyInstanceTaskPayload = {
  name?: string;
  environment?: string;
  portReservationId?: string;
  port?: number;
};

export type CreateWebServerTaskPayload = {
  request?: VelezApiWebserverApi.CreateWebServerRequest;
  deployBaselineTaskId?: string;
};

export type DropWebServerTaskPayload = {
  name?: string;
  environment?: string;
  adoptedContainerId?: string;
  isBound?: boolean;
};

export type OnboardWebServerTaskPayload = {
  name?: string;
  containerName?: string;
  containerId?: string;
  environment?: string;
  livenessProbe?: VelezApiVelezCommon.Probe;
  readinessProbe?: VelezApiVelezCommon.Probe;
};

export type IssueDindCertificateTaskPayload = {
  name?: string;
  environment?: string;
  dnsNames?: string[];
  enableSocketExposure?: boolean;
  socketHostPort?: number;
};

export type UpdateDindPortsTaskPayload = {
  name?: string;
  environment?: string;
  portRanges?: VelezApiDindApi.DindPortRange[];
};

export type SetDindSocketExposureTaskPayload = {
  name?: string;
  environment?: string;
  exposeSocket?: boolean;
  socketHostPort?: number;
};

export type CreateRedisInstanceTaskPayload = {
  request?: VelezApiRedisApi.CreateRedisInstanceRequest;
  deployBaselineTaskId?: string;
  portReservationId?: string;
  exposedPort?: number;
};

export type DropRedisInstanceTaskPayload = {
  name?: string;
  environment?: string;
};

export type AddRedisNodeTaskPayload = {
  request?: VelezApiRedisApi.AddRedisNodeRequest;
  deployBaselineTaskId?: string;
  portReservationId?: string;
  exposedPort?: number;
  sentinelPortReservationId?: string;
  sentinelExposedPort?: number;
  group?: string;
  masterHost?: string;
  masterPort?: number;
  pendingSecretOwner?: string;
  environment?: string;
};

export type CreateClickhouseInstanceTaskPayload = {
  request?: VelezApiClickhouseApi.CreateClickhouseInstanceRequest;
  deployBaselineTaskId?: string;
  portReservationId?: string;
  exposedPort?: number;
};

export type DropClickhouseInstanceTaskPayload = {
  name?: string;
  environment?: string;
};

export type AddClickhouseNodeTaskPayload = {
  request?: VelezApiClickhouseApi.AddClickhouseNodeRequest;
  deployBaselineTaskId?: string;
  portReservationId?: string;
  exposedPort?: number;
  group?: string;
  shard?: number;
  keeperServerId?: number;
  nativeExposedPort?: number;
  interserverExposedPort?: number;
  raftExposedPort?: number;
  environment?: string;
  pendingSecretOwner?: string;
};

export type CreateKafkaInstanceTaskPayload = {
  request?: VelezApiKafkaApi.CreateKafkaInstanceRequest;
  deployBaselineTaskId?: string;
  portReservationId?: string;
  exposedPort?: number;
  clusterId?: string;
  controllerExposedPort?: number;
};

export type DropKafkaInstanceTaskPayload = {
  name?: string;
  environment?: string;
};

export type AddKafkaNodeTaskPayload = {
  request?: VelezApiKafkaApi.AddKafkaNodeRequest;
  deployBaselineTaskId?: string;
  portReservationId?: string;
  exposedPort?: number;
  clusterId?: string;
  nodeId?: number;
  controllerEndpoint?: string;
  brokerExposedPort?: number;
  group?: string;
  environment?: string;
};

export type CreateGrafanaInstanceTaskPayload = {
  request?: VelezApiGrafanaApi.CreateGrafanaInstanceRequest;
  deployBaselineTaskId?: string;
  portReservationId?: string;
  exposedPort?: number;
  lokiServiceName?: string;
  vmServiceName?: string;
  tempoServiceName?: string;
  lokiInternalUrl?: string;
  vmInternalUrl?: string;
  tempoInternalUrl?: string;
  linkPlugin?: boolean;
};

export type DropGrafanaInstanceTaskPayload = {
  name?: string;
  environment?: string;
};

export type CreateLokiInstanceTaskPayload = {
  request?: VelezApiLokiApi.CreateLokiInstanceRequest;
  deployBaselineTaskId?: string;
  portReservationId?: string;
  exposedPort?: number;
};

export type DropLokiInstanceTaskPayload = {
  name?: string;
  environment?: string;
};

export type CreateVictoriaMetricsInstanceTaskPayload = {
  request?: VelezApiVictoriaMetricsApi.CreateVictoriaMetricsInstanceRequest;
  deployBaselineTaskId?: string;
  portReservationId?: string;
  exposedPort?: number;
};

export type DropVictoriaMetricsInstanceTaskPayload = {
  name?: string;
  environment?: string;
};

export type CreateTempoInstanceTaskPayload = {
  request?: VelezApiTempoApi.CreateTempoInstanceRequest;
  deployBaselineTaskId?: string;
  portReservationId?: string;
  exposedPort?: number;
};

export type DropTempoInstanceTaskPayload = {
  name?: string;
  environment?: string;
};

export type ApplyObservabilityConfigTaskPayload = {
  force?: boolean;
};

export type SetPgMetricsExporterTaskPayload = {
  postgresServiceName?: string;
  enabled?: boolean;
  portPublishChanged?: boolean;
};

export class TasksApi {
  static WatchTask(this:void, req: WatchTaskRequest, entityNotifier?: fm.NotifyStreamEntityArrival<TaskStatus>, initReq?: fm.InitReq): Promise<void> {
    return fm.fetchStreamingRequest<TaskStatus>(`/api/tasks/watch?${fm.renderURLSearchParams(req, [])}`, entityNotifier, {...initReq, method: "GET"});
  }
  static CreateSmerdStream(this:void, req: VelezApiVelezApi.CreateSmerdRequest, entityNotifier?: fm.NotifyStreamEntityArrival<TaskStatus>, initReq?: fm.InitReq): Promise<void> {
    return fm.fetchStreamingRequest<TaskStatus>(`/api/smerd/create/stream`, entityNotifier, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static WatchServiceUpgrade(this:void, req: WatchServiceUpgradeRequest, entityNotifier?: fm.NotifyStreamEntityArrival<TaskStatus>, initReq?: fm.InitReq): Promise<void> {
    return fm.fetchStreamingRequest<TaskStatus>(`/api/tasks/service_upgrade/${req.serviceName}?${fm.renderURLSearchParams(req, ["serviceName"])}`, entityNotifier, {...initReq, method: "GET"});
  }
  static DismissTask(this:void, req: DismissTaskRequest, initReq?: fm.InitReq): Promise<DismissTaskResponse> {
    return fm.fetchRequest<DismissTaskResponse>(`/api/tasks/dismiss`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
}