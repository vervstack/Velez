/* eslint-disable */
// @ts-nocheck

/**
 * This file is a generated Typescript file for GRPC Gateway, DO NOT MODIFY
 */

import * as fm from "./fetch.pb";
import * as GoogleProtobufTimestamp from "./google/protobuf/timestamp.pb";
import * as VelezApiVelezApi from "./velez_api.pb";
import * as VelezApiVelezCommon from "./velez_common.pb";

type Absent<T, K extends keyof T> = { [k in Exclude<keyof T, K>]?: undefined };

type OneOf<T> =
  | { [k in keyof T]?: undefined }
  | (keyof T extends infer K
      ? K extends string & keyof T
        ? { [k in K]: T[K] } & Absent<T, K>
        : never
      : never);

export enum DeploymentStatus {
  DEPLOYMENT_STATUS_UNKNOWN = "DEPLOYMENT_STATUS_UNKNOWN",
  SCHEDULED_DEPLOYMENT = "SCHEDULED_DEPLOYMENT",
  SCHEDULED_DELETION = "SCHEDULED_DELETION",
  SCHEDULED_UPGRADE = "SCHEDULED_UPGRADE",
  RUNNING = "RUNNING",
  FAILED = "FAILED",
  DELETED = "DELETED",
  STOPPED = "STOPPED",
}

export enum AddressScope {
  ADDRESS_SCOPE_UNSPECIFIED = "ADDRESS_SCOPE_UNSPECIFIED",
  ADDRESS_SCOPE_DOCKER = "ADDRESS_SCOPE_DOCKER",
  ADDRESS_SCOPE_VCN = "ADDRESS_SCOPE_VCN",
}

export enum NodeType {
  NODE_TYPE_SERVICE = "NODE_TYPE_SERVICE",
  NODE_TYPE_RESOURCE = "NODE_TYPE_RESOURCE",
}

export enum VervonomiconSource {
  VERVONOMICON_SOURCE_UNSPECIFIED = "VERVONOMICON_SOURCE_UNSPECIFIED",
  VERVONOMICON_SOURCE_IMAGE = "VERVONOMICON_SOURCE_IMAGE",
  VERVONOMICON_SOURCE_REPO = "VERVONOMICON_SOURCE_REPO",
  VERVONOMICON_SOURCE_PUSHED = "VERVONOMICON_SOURCE_PUSHED",
  VERVONOMICON_SOURCE_BUILTIN = "VERVONOMICON_SOURCE_BUILTIN",
}

export enum ResourceConnectionStatus {
  RESOURCE_CONNECTION_STATUS_UNSPECIFIED = "RESOURCE_CONNECTION_STATUS_UNSPECIFIED",
  RESOURCE_CONNECTION_STATUS_ALREADY_CONNECTED = "RESOURCE_CONNECTION_STATUS_ALREADY_CONNECTED",
  RESOURCE_CONNECTION_STATUS_MUST_PROVISION = "RESOURCE_CONNECTION_STATUS_MUST_PROVISION",
}

export type CreateServiceRequest = {
  name?: string;
  environment?: string;
};

export type CreateServiceResponse = Record<string, never>;

export type CreateService = Record<string, never>;

export type AboutService = {
  description?: string;
  originalName?: string;
  env?: string;
  serviceType?: string;
  team?: string;
  repo?: string;
  port?: string;
};

export type GetServiceRequest = {
  name?: string;
};

type BaseGetServiceResponse = {
  sidecars?: ServiceSidecar[];
  proxyBypassHosts?: string[];about?: AboutService;proxyUrl?: string;
};

export type GetServiceResponse = BaseGetServiceResponse &
  OneOf<{
    vervService: VervAppService;
  }>;

export type GetService = Record<string, never>;

export type SetServiceProxyRequest = {
  serviceName?: string;
  environment?: string;
  proxyUrl?: string;
  proxyBypassHosts?: string[];
};

export type SetServiceProxyResponse = Record<string, never>;

export type SetServiceProxy = Record<string, never>;

export type ServiceSidecar = {
  containerId?: string;
  containerName?: string;
  imageName?: string;
  status?: VelezApiVelezCommon.SmerdStatus;
};

export type VervAppService = {
  name?: string;
  currentDeploymentId?: string;
  status?: DeploymentStatus;
  labels?: string[];
  displayName?: string;
};

export type CreateDeployRequestUpgrade = {
  deploymentId?: string;
  image?: string;
};

export type CreateDeployRequestFromVervonomicon = {
  image?: string;
};

type BaseCreateDeployRequest = {
  serviceName?: string;
  environment?: string;
};

export type CreateDeployRequest = BaseCreateDeployRequest &
  OneOf<{
    new: VelezApiVelezApi.CreateSmerdRequest;
    upgrade: CreateDeployRequestUpgrade;
    vervonomicon: CreateDeployRequestFromVervonomicon;
  }>;

export type CreateDeployResponse = Record<string, never>;

export type CreateDeploy = Record<string, never>;

export type DeploymentInfo = {
  id?: string;
  status?: DeploymentStatus;
  specId?: string;
  createdAt?: GoogleProtobufTimestamp.Timestamp;
  image?: string;
  triggeredBy?: string;
  imageDigest?: string;
};

export type ListDeploymentsRequest = {
  paging?: VelezApiVelezCommon.Paging;
  serviceName?: string;
};

export type ListDeploymentsResponse = {
  deployments?: DeploymentInfo[];
  total?: string;
};

export type ListDeployments = Record<string, never>;

export type ListServicesRequest = {
  paging?: VelezApiVelezCommon.Paging;
  searchPattern?: string;
  includeInternal?: boolean;
};

export type ListServicesResponse = {
  Total?: string;
  services?: ServiceBaseInfo[];
  provisioning?: VelezApiVelezCommon.ProvisioningTask[];
};

export type ListServices = Record<string, never>;

export type ServiceBaseInfo = {
  name?: string;
  lastDeployedAt?: GoogleProtobufTimestamp.Timestamp;
  imageName?: string;
  status?: string;
  env?: string;
  repo?: string;
  labels?: string[];
  displayName?: string;
};

export type StopServiceRequest = {
  name?: string;
  environment?: string;
};

export type StopServiceResponse = Record<string, never>;

export type StopService = Record<string, never>;

export type RestartServiceRequest = {
  name?: string;
  environment?: string;
};

export type RestartServiceResponse = Record<string, never>;

export type RestartService = Record<string, never>;

export type RemoveServiceRequest = {
  name?: string;
  dropRunningInstances?: boolean;
  environment?: string;
};

export type RemoveServiceResponse = Record<string, never>;

export type RemoveService = Record<string, never>;

export type GetServiceMetricsRequest = {
  serviceName?: string;
  environment?: string;
};

export type GetServiceMetricsResponse = {
  cpuPercent?: number;
  memMi?: string;
  memMaxMi?: string;
  replicasRunning?: number;
  replicasDesired?: number;
  uptimeSeconds?: string;
};

export type GetServiceMetrics = Record<string, never>;

export type ResourceAddress = {
  host?: string;
  port?: number;
  scope?: AddressScope;
};

export type BoundResource = {
  name?: string;
  resourceType?: string;
  status?: string;
  webUiPort?: number;
  webUiHost?: string;
  addresses?: ResourceAddress[];
  isOnboarded?: boolean;
  linkedServiceName?: string;
  containerId?: string;
};

export type GetServiceResourcesRequest = {
  serviceName?: string;
};

export type GetServiceResourcesResponse = {
  resources?: BoundResource[];
};

export type GetServiceResources = Record<string, never>;

export type ServiceDependencyInfo = {
  serviceName?: string;
  proto?: string;
  requestRate?: number;
  nodeType?: NodeType;
};

export type GetServiceGraphRequest = {
  serviceName?: string;
};

export type GetServiceGraphResponse = {
  callers?: ServiceDependencyInfo[];
  dependencies?: ServiceDependencyInfo[];
};

export type GetServiceGraph = Record<string, never>;

export type ServiceEnvironmentInfo = {
  env?: string;
  status?: string;
  deployedVersion?: string;
  deployedAt?: GoogleProtobufTimestamp.Timestamp;
  health?: string;
  containerId?: string;
  containerName?: string;
};

export type GetServiceEnvironmentsRequest = {
  serviceName?: string;
};

export type GetServiceEnvironmentsResponse = {
  environments?: ServiceEnvironmentInfo[];
};

export type GetServiceEnvironments = Record<string, never>;

export type DescriptorFile = {
  path?: string;
  content?: Uint8Array;
};

export type ResourceReconciliation = {
  name?: string;
  resourceType?: string;
  status?: ResourceConnectionStatus;
};

export type BuildVervonomiconRequest = {
  serviceName?: string;
  environment?: string;
};

export type BuildVervonomicon = Record<string, never>;

export type GetVervonomiconRequest = {
  serviceName?: string;
  environment?: string;
};

export type GetVervonomiconResponse = {
  raw?: DescriptorFile[];
  resolvedYaml?: string;
  source?: VervonomiconSource;
  environment?: string;
  resourceStatuses?: ResourceReconciliation[];
};

export type GetVervonomicon = Record<string, never>;

export type ListOnboardingCandidatesRequest = Record<string, never>;

export type ListOnboardingCandidatesResponse = {
  candidates?: OnboardingCandidate[];
};

export type ListOnboardingCandidates = Record<string, never>;

export type OnboardingCandidate = {
  containerId?: string;
  containerName?: string;
  image?: string;
  nodeName?: string;
  environment?: string;
  serviceType?: string;
};

export class ServiceApi {
  static CreateService(this:void, req: CreateServiceRequest, initReq?: fm.InitReq): Promise<CreateServiceResponse> {
    return fm.fetchRequest<CreateServiceResponse>(`/api/service/create`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static GetService(this:void, req: GetServiceRequest, initReq?: fm.InitReq): Promise<GetServiceResponse> {
    return fm.fetchRequest<GetServiceResponse>(`/api/service/get`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static CreateDeploy(this:void, req: CreateDeployRequest, initReq?: fm.InitReq): Promise<CreateDeployResponse> {
    return fm.fetchRequest<CreateDeployResponse>(`/api/service/deploy/create`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static ListDeployments(this:void, req: ListDeploymentsRequest, initReq?: fm.InitReq): Promise<ListDeploymentsResponse> {
    return fm.fetchRequest<ListDeploymentsResponse>(`/api/service/deploy/list`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static ListServices(this:void, req: ListServicesRequest, initReq?: fm.InitReq): Promise<ListServicesResponse> {
    return fm.fetchRequest<ListServicesResponse>(`/api/service/list`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static ListOnboardingCandidates(this:void, req: ListOnboardingCandidatesRequest, initReq?: fm.InitReq): Promise<ListOnboardingCandidatesResponse> {
    return fm.fetchRequest<ListOnboardingCandidatesResponse>(`/api/service/onboarding_candidates/list`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static StopService(this:void, req: StopServiceRequest, initReq?: fm.InitReq): Promise<StopServiceResponse> {
    return fm.fetchRequest<StopServiceResponse>(`/api/service/stop`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static RestartService(this:void, req: RestartServiceRequest, initReq?: fm.InitReq): Promise<RestartServiceResponse> {
    return fm.fetchRequest<RestartServiceResponse>(`/api/service/restart`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static RemoveService(this:void, req: RemoveServiceRequest, initReq?: fm.InitReq): Promise<RemoveServiceResponse> {
    return fm.fetchRequest<RemoveServiceResponse>(`/api/service/remove`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static GetServiceMetrics(this:void, req: GetServiceMetricsRequest, initReq?: fm.InitReq): Promise<GetServiceMetricsResponse> {
    return fm.fetchRequest<GetServiceMetricsResponse>(`/api/service/metrics`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static GetServiceResources(this:void, req: GetServiceResourcesRequest, initReq?: fm.InitReq): Promise<GetServiceResourcesResponse> {
    return fm.fetchRequest<GetServiceResourcesResponse>(`/api/service/resources`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static GetServiceGraph(this:void, req: GetServiceGraphRequest, initReq?: fm.InitReq): Promise<GetServiceGraphResponse> {
    return fm.fetchRequest<GetServiceGraphResponse>(`/api/service/graph`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static GetServiceEnvironments(this:void, req: GetServiceEnvironmentsRequest, initReq?: fm.InitReq): Promise<GetServiceEnvironmentsResponse> {
    return fm.fetchRequest<GetServiceEnvironmentsResponse>(`/api/service/environments`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static SetServiceProxy(this:void, req: SetServiceProxyRequest, initReq?: fm.InitReq): Promise<SetServiceProxyResponse> {
    return fm.fetchRequest<SetServiceProxyResponse>(`/api/service/proxy/set`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static BuildVervonomicon(this:void, req: BuildVervonomiconRequest, initReq?: fm.InitReq): Promise<GetVervonomiconResponse> {
    return fm.fetchRequest<GetVervonomiconResponse>(`/api/service/vervonomicon/build`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static GetVervonomicon(this:void, req: GetVervonomiconRequest, initReq?: fm.InitReq): Promise<GetVervonomiconResponse> {
    return fm.fetchRequest<GetVervonomiconResponse>(`/api/service/vervonomicon`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
}