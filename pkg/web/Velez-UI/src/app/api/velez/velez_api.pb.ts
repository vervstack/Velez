/* eslint-disable */
// @ts-nocheck

/**
 * This file is a generated Typescript file for GRPC Gateway, DO NOT MODIFY
 */

import * as fm from "./fetch.pb";
import * as GoogleProtobufTimestamp from "./google/protobuf/timestamp.pb";
import * as VelezApiRunnersApi from "./runners_api.pb";
import * as VelezApiVelezCommon from "./velez_common.pb";
import * as VelezApiWebserverApi from "./webserver_api.pb";

type Absent<T, K extends keyof T> = { [k in Exclude<keyof T, K>]?: undefined };

type OneOf<T> =
  | { [k in keyof T]?: undefined }
  | (keyof T extends infer K
      ? K extends string & keyof T
        ? { [k in K]: T[K] } & Absent<T, K>
        : never
      : never);

export enum ValueOrigin {
  VALUE_ORIGIN_UNSPECIFIED = "VALUE_ORIGIN_UNSPECIFIED",
  TRANSFERRED = "TRANSFERRED",
  ADDED = "ADDED",
}

export enum LogStream {
  LOG_STREAM_UNSPECIFIED = "LOG_STREAM_UNSPECIFIED",
  STDOUT = "STDOUT",
  STDERR = "STDERR",
}

export type VersionRequest = Record<string, never>;

export type VersionResponse = {
  version?: string;
  os?: string;
  arch?: string;
  availablePorts?: string[];
};

export type Version = Record<string, never>;

export type CreateSmerdRequest = {
  name?: string;
  imageName?: string;
  hardware?: VelezApiVelezCommon.ContainerHardware;
  settings?: VelezApiVelezCommon.ContainerSettings;
  command?: string;
  env?: Record<string, string>;
  healthcheck?: VelezApiVelezCommon.ContainerHealthcheck;
  labels?: Record<string, string>;
  ignoreConfig?: boolean;
  useImagePorts?: boolean;
  autoUpgrade?: boolean;
  restart?: VelezApiVelezCommon.RestartPolicy;
  verv?: VelezApiVelezCommon.MatreshkaConfigSpec;
  isDeclarativeDeploy?: boolean;
  plain?: VelezApiVelezCommon.FileConfig[];
  environment?: string;
  repo?: string;
  livenessProbe?: VelezApiVelezCommon.Probe;
  readinessProbe?: VelezApiVelezCommon.Probe;
};

export type CreateSmerd = Record<string, never>;

export type ListSmerdsRequest = {
  limit?: number;
  name?: string;
  id?: string;
  label?: Record<string, string>;
  environment?: string;
};

export type ListSmerdsResponse = {
  smerds?: VelezApiVelezCommon.Smerd[];
};

export type ListSmerds = Record<string, never>;

export type ListContainersRequest = {
  environment?: string;
  limit?: number;
  filters?: VelezApiVelezCommon.ContainerFilter[];
};

export type ListContainersResponse = {
  containers?: VelezApiVelezCommon.DockerContainer[];
};

export type ListContainers = Record<string, never>;

export type ListContainerImageVersionsRequest = {
  containerId?: string;
  environment?: string;
  image?: string;
};

export type ListContainerImageVersionsResponse = {
  tags?: string[];
};

export type ListContainerImageVersions = Record<string, never>;

export type FinishOnboardingRequest = {
  containerId?: string;
  environment?: string;
};

export type FinishOnboardingResponse = Record<string, never>;

export type FinishOnboarding = Record<string, never>;

export type RegisterContainerRequestBindMountLink = {
  source?: string;
  volumeName?: string;
  isKeptAsBind?: boolean;
  containerId?: string;
};

export type RegisterContainerRequestS3Pattern = {
  instanceName?: string;
  adminToken?: string;
};

export type RegisterContainerRequestCouchdbPattern = {
  instanceName?: string;
  adminUsername?: string;
  adminPassword?: string;
};

export type RegisterContainerRequestRedisPattern = {
  instanceName?: string;
  adminPassword?: string;
};

export type RegisterContainerRequestClickhousePattern = {
  instanceName?: string;
  adminUsername?: string;
  adminPassword?: string;
};

export type RegisterContainerRequestKafkaPattern = {
  instanceName?: string;
};

export type RegisterContainerRequestGenericPattern = Record<string, never>;

export type RegisterContainerRequestPgPattern = {
  superuser?: string;
  password?: string;
};

export type RegisterContainerRequestRegistryPattern = {
  username?: string;
  password?: string;
};

export type RegisterContainerRequestRunnerPattern = {
  provider?: VelezApiRunnersApi.RunnerProvider;
  scope?: VelezApiRunnersApi.RunnerScope;
  target?: string;
  baseUrl?: string;
  labels?: string[];
  dockerImage?: string;
  concurrent?: number;
  accessToken?: string;
  registrationToken?: string;
};

type BaseRegisterContainerRequest = {
  containerId?: string;
  environment?: string;
  serviceName?: string;
  bindMountLinks?: RegisterContainerRequestBindMountLink[];
  keepPortMapping?: boolean;
  ports?: VelezApiVelezCommon.Port[];
  serviceContainerId?: string;
  rootContainerId?: string;
  isElevatedAccessAllowed?: boolean;
  previewToken?: string;
  replaceRootPorts?: boolean;imageTag?: string;imageName?: string;
};

export type RegisterContainerRequest = BaseRegisterContainerRequest &
  OneOf<{
    generic: RegisterContainerRequestGenericPattern;
    pg: RegisterContainerRequestPgPattern;
    registry: RegisterContainerRequestRegistryPattern;
    runner: RegisterContainerRequestRunnerPattern;
    s3: RegisterContainerRequestS3Pattern;
    couchdb: RegisterContainerRequestCouchdbPattern;
    redis: RegisterContainerRequestRedisPattern;
    clickhouse: RegisterContainerRequestClickhousePattern;
    kafka: RegisterContainerRequestKafkaPattern;
  }>;

export type RegisterContainerResponse = {
  entityId?: string;
  action?: string;
};

export type RegisterContainer = Record<string, never>;

type BasePreviewRegisterContainerRequest = {
  containerId?: string;
  environment?: string;
  serviceName?: string;
  rootContainerId?: string;
  serviceContainerId?: string;
  registerRequest?: RegisterContainerRequest;
};

export type PreviewRegisterContainerRequest = BasePreviewRegisterContainerRequest &
  OneOf<{
    generic: RegisterContainerRequestGenericPattern;
    pg: RegisterContainerRequestPgPattern;
    registry: RegisterContainerRequestRegistryPattern;
    runner: RegisterContainerRequestRunnerPattern;
  }>;

export type PreviewRegisterContainerResponse = {
  containers?: ContainerPreview[];
  blocks?: VelezApiWebserverApi.OnboardPreviewBlock[];
  targetYaml?: string;
  previewToken?: string;
};

export type PreviewRegisterContainer = Record<string, never>;

export type PreviewValue = {
  key?: string;
  value?: string;
  origin?: ValueOrigin;
  isSecret?: boolean;
};

export type ContainerPreview = {
  containerId?: string;
  name?: string;
  imageName?: string;
  isRoot?: boolean;
  isService?: boolean;
  networkMode?: PreviewValue;
  env?: PreviewValue[];
  labels?: PreviewValue[];
  mounts?: PreviewValue[];
  ports?: PreviewValue[];
};

export type GetContainerRequest = {
  id?: string;
  environment?: string;
};

export type GetContainer = Record<string, never>;

export type WatchContainerLogsRequest = {
  id?: string;
  environment?: string;
  tail?: number;
  isFollow?: boolean;
};

export type WatchContainerLogsResponse = {
  timestamp?: GoogleProtobufTimestamp.Timestamp;
  stream?: LogStream;
  text?: string;
};

export type WatchContainerLogs = Record<string, never>;

export type StartContainerRequest = {
  id?: string;
  environment?: string;
};

export type StartContainerResponse = Record<string, never>;

export type StartContainer = Record<string, never>;

export type StopContainerRequest = {
  id?: string;
  environment?: string;
};

export type StopContainerResponse = Record<string, never>;

export type StopContainer = Record<string, never>;

export type RestartContainerRequest = {
  id?: string;
  environment?: string;
};

export type RestartContainerResponse = Record<string, never>;

export type RestartContainer = Record<string, never>;

export type DropSmerdRequest = {
  uuids?: string[];
  name?: string[];
  environment?: string;
};

export type DropSmerdResponseError = {
  uuid?: string;
  cause?: string;
};

export type DropSmerdResponse = {
  failed?: DropSmerdResponseError[];
  successful?: string[];
};

export type DropSmerd = Record<string, never>;

export type GetHardwareRequest = Record<string, never>;

export type GetHardwareResponseValue = {
  value?: string;
  err?: string;
};

export type GetHardwareResponse = {
  cpu?: GetHardwareResponseValue;
  diskMem?: GetHardwareResponseValue;
  ram?: GetHardwareResponseValue;
  portsAvailable?: number[];
  portsOccupied?: number[];
  isRunningInContainer?: boolean;
  nodeRegion?: string;
};

export type GetHardware = Record<string, never>;

export type AssembleConfigRequest = {
  imageName?: string;
  serviceName?: string;
};

export type AssembleConfigResponse = {
  config?: Uint8Array;
};

export type AssembleConfig = Record<string, never>;

export type UpgradeSmerdRequest = {
  name?: string;
  image?: string;
  environment?: string;
  stopOldFirst?: boolean;
  livenessProbe?: VelezApiVelezCommon.Probe;
  readinessProbe?: VelezApiVelezCommon.Probe;
};

export type UpgradeSmerdResponse = Record<string, never>;

export type UpgradeSmerd = Record<string, never>;

export type MakeConnectionsRequest = {
  connections?: VelezApiVelezCommon.Connection[];
};

export type MakeConnectionsResponse = Record<string, never>;

export type MakeConnections = Record<string, never>;

export type BreakConnectionsRequest = {
  connections?: VelezApiVelezCommon.Connection[];
};

export type BreakConnectionsResponse = Record<string, never>;

export type BreakConnections = Record<string, never>;

export type SearchImagesRequest = {
  name?: string;
  useRegistry?: boolean;
  useOnlyOfficial?: boolean;
  registryId?: string;
};

export type SearchImagesResponse = {
  images?: VelezApiVelezCommon.SearchImageItem[];
};

export type SearchImages = Record<string, never>;

export type VolumeInfo = {
  name?: string;
  sizeBytes?: string;
};

export type ListVolumesRequest = {
  includeUsage?: boolean;
};

export type ListVolumesResponse = {
  volumes?: VolumeInfo[];
  totalSizeBytes?: string;
};

export type ListVolumes = Record<string, never>;

export type SelfRedeployRequest = {
  image?: string;
};

export type SelfRedeployResponse = {
  accepted?: boolean;
};

export type SelfRedeploy = Record<string, never>;

export type CheckPortAvailabilityRequest = {
  port?: number;
};

export type CheckPortAvailabilityResponse = {
  available?: boolean;
  reason?: string;
};

export type CheckPortAvailability = Record<string, never>;

export class VelezAPI {
  static Version(this:void, req: VersionRequest, initReq?: fm.InitReq): Promise<VersionResponse> {
    return fm.fetchRequest<VersionResponse>(`/api/version?${fm.renderURLSearchParams(req, [])}`, {...initReq, method: "GET"});
  }
  static CheckPortAvailability(this:void, req: CheckPortAvailabilityRequest, initReq?: fm.InitReq): Promise<CheckPortAvailabilityResponse> {
    return fm.fetchRequest<CheckPortAvailabilityResponse>(`/api/ports/check?${fm.renderURLSearchParams(req, [])}`, {...initReq, method: "GET"});
  }
  static CreateSmerd(this:void, req: CreateSmerdRequest, initReq?: fm.InitReq): Promise<VelezApiVelezCommon.Smerd> {
    return fm.fetchRequest<VelezApiVelezCommon.Smerd>(`/api/smerd/create`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static ListSmerds(this:void, req: ListSmerdsRequest, initReq?: fm.InitReq): Promise<ListSmerdsResponse> {
    return fm.fetchRequest<ListSmerdsResponse>(`/api/smerd/list`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static ListContainers(this:void, req: ListContainersRequest, initReq?: fm.InitReq): Promise<ListContainersResponse> {
    return fm.fetchRequest<ListContainersResponse>(`/api/container/list`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static RegisterContainer(this:void, req: RegisterContainerRequest, initReq?: fm.InitReq): Promise<RegisterContainerResponse> {
    return fm.fetchRequest<RegisterContainerResponse>(`/api/container/register`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static PreviewRegisterContainer(this:void, req: PreviewRegisterContainerRequest, initReq?: fm.InitReq): Promise<PreviewRegisterContainerResponse> {
    return fm.fetchRequest<PreviewRegisterContainerResponse>(`/api/container/register/preview`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static GetContainer(this:void, req: GetContainerRequest, initReq?: fm.InitReq): Promise<VelezApiVelezCommon.DockerContainer> {
    return fm.fetchRequest<VelezApiVelezCommon.DockerContainer>(`/api/container/${req.id}?${fm.renderURLSearchParams(req, ["id"])}`, {...initReq, method: "GET"});
  }
  static WatchContainerLogs(this:void, req: WatchContainerLogsRequest, entityNotifier?: fm.NotifyStreamEntityArrival<WatchContainerLogsResponse>, initReq?: fm.InitReq): Promise<void> {
    return fm.fetchStreamingRequest<WatchContainerLogsResponse>(`/api/container/${req.id}/logs?${fm.renderURLSearchParams(req, ["id"])}`, entityNotifier, {...initReq, method: "GET"});
  }
  static ListContainerImageVersions(this:void, req: ListContainerImageVersionsRequest, initReq?: fm.InitReq): Promise<ListContainerImageVersionsResponse> {
    return fm.fetchRequest<ListContainerImageVersionsResponse>(`/api/container/${req.containerId}/image_versions?${fm.renderURLSearchParams(req, ["containerId"])}`, {...initReq, method: "GET"});
  }
  static FinishOnboarding(this:void, req: FinishOnboardingRequest, initReq?: fm.InitReq): Promise<FinishOnboardingResponse> {
    return fm.fetchRequest<FinishOnboardingResponse>(`/api/container/finish_onboarding`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static StartContainer(this:void, req: StartContainerRequest, initReq?: fm.InitReq): Promise<StartContainerResponse> {
    return fm.fetchRequest<StartContainerResponse>(`/api/container/${req.id}/start`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static StopContainer(this:void, req: StopContainerRequest, initReq?: fm.InitReq): Promise<StopContainerResponse> {
    return fm.fetchRequest<StopContainerResponse>(`/api/container/${req.id}/stop`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static RestartContainer(this:void, req: RestartContainerRequest, initReq?: fm.InitReq): Promise<RestartContainerResponse> {
    return fm.fetchRequest<RestartContainerResponse>(`/api/container/${req.id}/restart`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static DropSmerd(this:void, req: DropSmerdRequest, initReq?: fm.InitReq): Promise<DropSmerdResponse> {
    return fm.fetchRequest<DropSmerdResponse>(`/api/smerd/drop`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static GetHardware(this:void, req: GetHardwareRequest, initReq?: fm.InitReq): Promise<GetHardwareResponse> {
    return fm.fetchRequest<GetHardwareResponse>(`/api/hardware?${fm.renderURLSearchParams(req, [])}`, {...initReq, method: "GET"});
  }
  static UpgradeSmerd(this:void, req: UpgradeSmerdRequest, initReq?: fm.InitReq): Promise<UpgradeSmerdResponse> {
    return fm.fetchRequest<UpgradeSmerdResponse>(`/api/smerd/upgrade`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static AssembleConfig(this:void, req: AssembleConfigRequest, initReq?: fm.InitReq): Promise<AssembleConfigResponse> {
    return fm.fetchRequest<AssembleConfigResponse>(`/api/config/assemble`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static MakeConnections(this:void, req: MakeConnectionsRequest, initReq?: fm.InitReq): Promise<MakeConnectionsResponse> {
    return fm.fetchRequest<MakeConnectionsResponse>(`/api/smerd/connect`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static BreakConnections(this:void, req: BreakConnectionsRequest, initReq?: fm.InitReq): Promise<BreakConnectionsResponse> {
    return fm.fetchRequest<BreakConnectionsResponse>(`/api/smerd/disconnect`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static SearchImages(this:void, req: SearchImagesRequest, initReq?: fm.InitReq): Promise<SearchImagesResponse> {
    return fm.fetchRequest<SearchImagesResponse>(`/api/images`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static ListVolumes(this:void, req: ListVolumesRequest, initReq?: fm.InitReq): Promise<ListVolumesResponse> {
    return fm.fetchRequest<ListVolumesResponse>(`/api/volumes?${fm.renderURLSearchParams(req, [])}`, {...initReq, method: "GET"});
  }
  static SelfRedeploy(this:void, req: SelfRedeployRequest, initReq?: fm.InitReq): Promise<SelfRedeployResponse> {
    return fm.fetchRequest<SelfRedeployResponse>(`/api/self-redeploy`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
}