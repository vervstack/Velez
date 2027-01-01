/* eslint-disable */
// @ts-nocheck

/**
 * This file is a generated Typescript file for GRPC Gateway, DO NOT MODIFY
 */

import * as fm from "./fetch.pb";
import * as GoogleProtobufTimestamp from "./google/protobuf/timestamp.pb";
import * as VelezApiVelezCommon from "./velez_common.pb";

type Absent<T, K extends keyof T> = { [k in Exclude<keyof T, K>]?: undefined };

type OneOf<T> =
  | { [k in keyof T]?: undefined }
  | (keyof T extends infer K
      ? K extends string & keyof T
        ? { [k in K]: T[K] } & Absent<T, K>
        : never
      : never);

export enum VervPluginType {
  unknown_service_type = "unknown_service_type",
  matreshka = "matreshka",
  makosh = "makosh",
  webserver = "webserver",
  headscale = "headscale",
  portainer = "portainer",
  statefull_pg = "statefull_pg",
  registry = "registry",
  auto_update = "auto_update",
  grafana = "grafana",
}

export enum RegistryType {
  REGISTRY_TYPE_UNSPECIFIED = "REGISTRY_TYPE_UNSPECIFIED",
  REGISTRY_TYPE_DOCKERHUB = "REGISTRY_TYPE_DOCKERHUB",
  REGISTRY_TYPE_GENERIC_V2 = "REGISTRY_TYPE_GENERIC_V2",
}

export enum VervPluginState {
  unknown = "unknown",
  running = "running",
  warning = "warning",
  dead = "dead",
  disabled = "disabled",
}

export type ListVervPluginsRequest = Record<string, never>;

export type ListVervPluginsResponse = {
  plugins?: VervPlugin[];
};

export type ListVervPlugins = Record<string, never>;

export type VervPlugin = {
  type?: VervPluginType;
  port?: number;
  state?: VervPluginState;
};

type BaseEnablePluginRequest = {
  plugin?: VervPluginType;
};

export type EnablePluginRequest = BaseEnablePluginRequest &
  OneOf<{
    statefullCluster: EnableStatefullCluster;
    headscaleServer: EnableHeadscaleServer;
    registry: EnableRegistry;
  }>;

export type EnablePluginResponse = {
  entityId?: string;
  action?: string;
  networkId?: string;
};

export type EnablePlugin = Record<string, never>;

export type InitMasterRequest = Record<string, never>;

export type InitMasterResponse = Record<string, never>;

export type InitMaster = Record<string, never>;

export type ConnectSlaveRequest = Record<string, never>;

export type ConnectSlaveResponse = Record<string, never>;

export type ConnectSlave = Record<string, never>;

export type EnableStatefullCluster = {
  isExposePort?: boolean;
  exposeToPort?: string;
};

export type EnableRegistry = {
  exposeToPort?: number;
  username?: string;
};

export type EnableHeadscaleServerExternalHeadscaleConnection = {
  url?: string;
  token?: string;
};

export type EnableHeadscaleServerDeployHeadscaleConfig = {
  customPort?: number;
  customImage?: string;
};

type BaseEnableHeadscaleServer = {
};

export type EnableHeadscaleServer = BaseEnableHeadscaleServer &
  OneOf<{
    deployConfig: EnableHeadscaleServerDeployHeadscaleConfig;
    externalConnect: EnableHeadscaleServerExternalHeadscaleConnection;
  }>;

export type ListNodesRequest = {
  paging?: VelezApiVelezCommon.Paging;
};

export type ListNodesResponse = {
  nodes?: VelezApiVelezCommon.NodeBaseInfo[];
  total?: string;
};

export type ListNodes = Record<string, never>;

export type Plugin = {
  type?: VervPluginType;
  state?: VervPluginState;
  serviceName?: string;
  nodeIds?: string[];
  masterNodeId?: string;
};

export type ListPluginsRequest = Record<string, never>;

export type ListPluginsResponse = {
  plugins?: Plugin[];
};

export type ListPlugins = Record<string, never>;

export type Environment = {
  id?: string;
  name?: string;
  suffix?: string;
  createdAt?: GoogleProtobufTimestamp.Timestamp;
  updatedAt?: GoogleProtobufTimestamp.Timestamp;
  dockerHost?: string;
};

export type ListEnvironmentsRequest = Record<string, never>;

export type ListEnvironmentsResponse = {
  environments?: Environment[];
};

export type ListEnvironments = Record<string, never>;

export type CreateEnvironmentRequest = {
  name?: string;
  suffix?: string;
  dockerHost?: string;
};

export type CreateEnvironmentResponse = {
  environment?: Environment;
};

export type CreateEnvironment = Record<string, never>;

export type UpdateEnvironmentRequest = {
  id?: string;
  name?: string;
  suffix?: string;
  dockerHost?: string;
};

export type UpdateEnvironmentResponse = {
  environment?: Environment;
};

export type UpdateEnvironment = Record<string, never>;

export type DeleteEnvironmentRequest = {
  id?: string;
  name?: string;
};

export type DeleteEnvironmentResponse = Record<string, never>;

export type DeleteEnvironment = Record<string, never>;

export type Registry = {
  id?: string;
  name?: string;
  type?: RegistryType;
  url?: string;
  username?: string;
  isDefault?: boolean;
  createdAt?: GoogleProtobufTimestamp.Timestamp;
  updatedAt?: GoogleProtobufTimestamp.Timestamp;
};

export type ListRegistriesRequest = Record<string, never>;

export type ListRegistriesResponse = {
  registries?: Registry[];
};

export type ListRegistries = Record<string, never>;

export type CreateRegistryRequest = {
  name?: string;
  type?: RegistryType;
  url?: string;
  username?: string;
  secret?: string;
  isDefault?: boolean;
};

export type CreateRegistryResponse = {
  registry?: Registry;
};

export type CreateRegistry = Record<string, never>;

export type UpdateRegistryRequest = {
  id?: string;
  name?: string;
  type?: RegistryType;
  url?: string;
  username?: string;
  secret?: string;
  isDefault?: boolean;
};

export type UpdateRegistryResponse = {
  registry?: Registry;
};

export type UpdateRegistry = Record<string, never>;

export type DeleteRegistryRequest = {
  id?: string;
  name?: string;
};

export type DeleteRegistryResponse = Record<string, never>;

export type DeleteRegistry = Record<string, never>;

export class ControlPlaneAPI {
  static EnablePlugin(this:void, req: EnablePluginRequest, initReq?: fm.InitReq): Promise<EnablePluginResponse> {
    return fm.fetchRequest<EnablePluginResponse>(`/api/control_plane/plugin/enable`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static ConnectSlave(this:void, req: ConnectSlaveRequest, initReq?: fm.InitReq): Promise<ConnectSlaveResponse> {
    return fm.fetchRequest<ConnectSlaveResponse>(`/api/control_plane/slave/connect`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static ListNodes(this:void, req: ListNodesRequest, initReq?: fm.InitReq): Promise<ListNodesResponse> {
    return fm.fetchRequest<ListNodesResponse>(`/api/control_plane/nodes/list`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static ListPlugins(this:void, req: ListPluginsRequest, initReq?: fm.InitReq): Promise<ListPluginsResponse> {
    return fm.fetchRequest<ListPluginsResponse>(`/api/control_plane/plugins?${fm.renderURLSearchParams(req, [])}`, {...initReq, method: "GET"});
  }
  static ListEnvironments(this:void, req: ListEnvironmentsRequest, initReq?: fm.InitReq): Promise<ListEnvironmentsResponse> {
    return fm.fetchRequest<ListEnvironmentsResponse>(`/api/control_plane/environments/list`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static CreateEnvironment(this:void, req: CreateEnvironmentRequest, initReq?: fm.InitReq): Promise<CreateEnvironmentResponse> {
    return fm.fetchRequest<CreateEnvironmentResponse>(`/api/control_plane/environments/create`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static UpdateEnvironment(this:void, req: UpdateEnvironmentRequest, initReq?: fm.InitReq): Promise<UpdateEnvironmentResponse> {
    return fm.fetchRequest<UpdateEnvironmentResponse>(`/api/control_plane/environments/update`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static DeleteEnvironment(this:void, req: DeleteEnvironmentRequest, initReq?: fm.InitReq): Promise<DeleteEnvironmentResponse> {
    return fm.fetchRequest<DeleteEnvironmentResponse>(`/api/control_plane/environments/delete`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static ListRegistries(this:void, req: ListRegistriesRequest, initReq?: fm.InitReq): Promise<ListRegistriesResponse> {
    return fm.fetchRequest<ListRegistriesResponse>(`/api/control_plane/registries/list`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static CreateRegistry(this:void, req: CreateRegistryRequest, initReq?: fm.InitReq): Promise<CreateRegistryResponse> {
    return fm.fetchRequest<CreateRegistryResponse>(`/api/control_plane/registries/create`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static UpdateRegistry(this:void, req: UpdateRegistryRequest, initReq?: fm.InitReq): Promise<UpdateRegistryResponse> {
    return fm.fetchRequest<UpdateRegistryResponse>(`/api/control_plane/registries/update`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static DeleteRegistry(this:void, req: DeleteRegistryRequest, initReq?: fm.InitReq): Promise<DeleteRegistryResponse> {
    return fm.fetchRequest<DeleteRegistryResponse>(`/api/control_plane/registries/delete`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
}