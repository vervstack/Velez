/* eslint-disable */
// @ts-nocheck

/**
 * This file is a generated Typescript file for GRPC Gateway, DO NOT MODIFY
 */

import * as fm from "./fetch.pb";
import * as GoogleProtobufTimestamp from "./google/protobuf/timestamp.pb";
import * as VelezApiVelezCommon from "./velez_common.pb";


export type RedisInstance = {
  name?: string;
  port?: number;
  exposedPort?: number;
  environment?: string;
  status?: string;
  createdAt?: GoogleProtobufTimestamp.Timestamp;
  displayName?: string;
  role?: string;
  group?: string;
  masterEndpoint?: string;
};

export type CreateRedisInstanceRequest = {
  name?: string;
  environment?: string;
  box?: string;
  isPortPublished?: boolean;
  port?: number;
  ownerService?: string;
};

export type CreateRedisInstanceResponse = {
  entityId?: string;
  action?: string;
};

export type CreateRedisInstance = Record<string, never>;

export type ListRedisInstancesRequest = Record<string, never>;

export type ListRedisInstancesResponse = {
  instances?: RedisInstance[];
  total?: number;
  provisioning?: VelezApiVelezCommon.ProvisioningTask[];
};

export type ListRedisInstances = Record<string, never>;

export type DropRedisInstanceRequest = {
  name?: string;
};

export type DropRedisInstanceResponse = {
  entityId?: string;
  action?: string;
};

export type DropRedisInstance = Record<string, never>;

export type GetRedisInstanceCredentialsRequest = {
  name?: string;
};

export type GetRedisInstanceCredentialsResponse = {
  adminPassword?: string;
  internalEndpoint?: string;
  externalEndpoint?: string;
  vpnEndpoint?: string;
  role?: string;
  group?: string;
  currentMasterEndpoint?: string;
  replicaEndpoints?: string[];
  sentinelEndpoints?: string[];
};

export type GetRedisInstanceCredentials = Record<string, never>;

export type AddRedisNodeRequest = {
  targetName?: string;
  name?: string;
  environment?: string;
  box?: string;
  isPortPublished?: boolean;
  port?: number;
  sourceMasterEndpoint?: string;
  sourcePassword?: string;
  replicaAnnounceHost?: string;
  replicaAnnouncePort?: number;
};

export type AddRedisNodeResponse = {
  entityId?: string;
  action?: string;
};

export type AddRedisNode = Record<string, never>;

export type GetRedisTopologyRequest = {
  name?: string;
};

export type GetRedisTopologyResponse = {
  group?: string;
  role?: string;
  currentMasterEndpoint?: string;
  sentinelMasterName?: string;
  nodes?: RedisTopologyNode[];
};

export type GetRedisTopology = Record<string, never>;

export type RedisTopologyNode = {
  name?: string;
  displayName?: string;
  role?: string;
  endpoint?: string;
  status?: string;
};

export class RedisAPI {
  static CreateRedisInstance(this:void, req: CreateRedisInstanceRequest, initReq?: fm.InitReq): Promise<CreateRedisInstanceResponse> {
    return fm.fetchRequest<CreateRedisInstanceResponse>(`/api/redis/create`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static ListRedisInstances(this:void, req: ListRedisInstancesRequest, initReq?: fm.InitReq): Promise<ListRedisInstancesResponse> {
    return fm.fetchRequest<ListRedisInstancesResponse>(`/api/redis/list`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static DropRedisInstance(this:void, req: DropRedisInstanceRequest, initReq?: fm.InitReq): Promise<DropRedisInstanceResponse> {
    return fm.fetchRequest<DropRedisInstanceResponse>(`/api/redis/drop`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static GetRedisInstanceCredentials(this:void, req: GetRedisInstanceCredentialsRequest, initReq?: fm.InitReq): Promise<GetRedisInstanceCredentialsResponse> {
    return fm.fetchRequest<GetRedisInstanceCredentialsResponse>(`/api/redis/${req.name}/credentials?${fm.renderURLSearchParams(req, ["name"])}`, {...initReq, method: "GET"});
  }
  static AddRedisNode(this:void, req: AddRedisNodeRequest, initReq?: fm.InitReq): Promise<AddRedisNodeResponse> {
    return fm.fetchRequest<AddRedisNodeResponse>(`/api/redis/nodes/add`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static GetRedisTopology(this:void, req: GetRedisTopologyRequest, initReq?: fm.InitReq): Promise<GetRedisTopologyResponse> {
    return fm.fetchRequest<GetRedisTopologyResponse>(`/api/redis/topology`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
}