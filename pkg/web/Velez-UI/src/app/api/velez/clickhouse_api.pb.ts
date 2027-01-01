/* eslint-disable */
// @ts-nocheck

/**
 * This file is a generated Typescript file for GRPC Gateway, DO NOT MODIFY
 */

import * as fm from "./fetch.pb";
import * as GoogleProtobufTimestamp from "./google/protobuf/timestamp.pb";
import * as VelezApiVelezCommon from "./velez_common.pb";


export type ClickhouseInstance = {
  name?: string;
  port?: number;
  exposedPort?: number;
  adminUsername?: string;
  environment?: string;
  status?: string;
  createdAt?: GoogleProtobufTimestamp.Timestamp;
  displayName?: string;
  group?: string;
  shard?: number;
  replica?: string;
};

export type CreateClickhouseInstanceRequest = {
  name?: string;
  environment?: string;
  box?: string;
  adminUsername?: string;
  isPortPublished?: boolean;
  port?: number;
  ownerService?: string;
};

export type CreateClickhouseInstanceResponse = {
  entityId?: string;
  action?: string;
};

export type CreateClickhouseInstance = Record<string, never>;

export type ListClickhouseInstancesRequest = Record<string, never>;

export type ListClickhouseInstancesResponse = {
  instances?: ClickhouseInstance[];
  total?: number;
  provisioning?: VelezApiVelezCommon.ProvisioningTask[];
};

export type ListClickhouseInstances = Record<string, never>;

export type DropClickhouseInstanceRequest = {
  name?: string;
};

export type DropClickhouseInstanceResponse = {
  entityId?: string;
  action?: string;
};

export type DropClickhouseInstance = Record<string, never>;

export type GetClickhouseInstanceCredentialsRequest = {
  name?: string;
};

export type GetClickhouseInstanceCredentialsResponse = {
  adminUsername?: string;
  adminPassword?: string;
  internalHttpUrl?: string;
  externalHttpUrl?: string;
  vpnHttpUrl?: string;
  webUiUrl?: string;
  internalTcpEndpoint?: string;
  externalTcpEndpoint?: string;
  group?: string;
  shard?: number;
  replica?: string;
};

export type GetClickhouseInstanceCredentials = Record<string, never>;

export type AddClickhouseNodeRequest = {
  targetName?: string;
  name?: string;
  role?: string;
  environment?: string;
  box?: string;
  isPortPublished?: boolean;
  port?: number;
  nativePort?: number;
  interserverPort?: number;
  raftPort?: number;
  reachableHost?: string;
  raftReachableHost?: string;
  sourceHttpUrl?: string;
  sourceAdminUsername?: string;
  sourceAdminPassword?: string;
};

export type AddClickhouseNodeResponse = {
  entityId?: string;
  action?: string;
};

export type AddClickhouseNode = Record<string, never>;

export type GetClickhouseTopologyRequest = {
  name?: string;
};

export type GetClickhouseTopologyResponse = {
  group?: string;
  shards?: ClickhouseShardInfo[];
  keeperServerIds?: number[];
};

export type GetClickhouseTopology = Record<string, never>;

export type ClickhouseShardInfo = {
  shard?: number;
  replicas?: ClickhouseReplicaInfo[];
};

export type ClickhouseReplicaInfo = {
  name?: string;
  replicaName?: string;
  nativeEndpoint?: string;
  httpEndpoint?: string;
  status?: string;
};

export type ClickhouseDatabase = {
  name?: string;
  engine?: string;
  sizeBytes?: string;
};

export type ListClickhouseDatabasesRequest = {
  instanceName?: string;
};

export type ListClickhouseDatabasesResponse = {
  databases?: ClickhouseDatabase[];
  total?: number;
};

export type ListClickhouseDatabases = Record<string, never>;

export type CreateClickhouseDatabaseRequest = {
  instanceName?: string;
  name?: string;
  replicated?: boolean;
  ownerService?: string;
};

export type CreateClickhouseDatabaseResponse = Record<string, never>;

export type CreateClickhouseDatabase = Record<string, never>;

export type DeleteClickhouseDatabaseRequest = {
  instanceName?: string;
  name?: string;
};

export type DeleteClickhouseDatabaseResponse = Record<string, never>;

export type DeleteClickhouseDatabase = Record<string, never>;

export class ClickhouseAPI {
  static CreateClickhouseInstance(this:void, req: CreateClickhouseInstanceRequest, initReq?: fm.InitReq): Promise<CreateClickhouseInstanceResponse> {
    return fm.fetchRequest<CreateClickhouseInstanceResponse>(`/api/clickhouse/create`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static ListClickhouseInstances(this:void, req: ListClickhouseInstancesRequest, initReq?: fm.InitReq): Promise<ListClickhouseInstancesResponse> {
    return fm.fetchRequest<ListClickhouseInstancesResponse>(`/api/clickhouse/list`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static DropClickhouseInstance(this:void, req: DropClickhouseInstanceRequest, initReq?: fm.InitReq): Promise<DropClickhouseInstanceResponse> {
    return fm.fetchRequest<DropClickhouseInstanceResponse>(`/api/clickhouse/drop`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static GetClickhouseInstanceCredentials(this:void, req: GetClickhouseInstanceCredentialsRequest, initReq?: fm.InitReq): Promise<GetClickhouseInstanceCredentialsResponse> {
    return fm.fetchRequest<GetClickhouseInstanceCredentialsResponse>(`/api/clickhouse/${req.name}/credentials?${fm.renderURLSearchParams(req, ["name"])}`, {...initReq, method: "GET"});
  }
  static AddClickhouseNode(this:void, req: AddClickhouseNodeRequest, initReq?: fm.InitReq): Promise<AddClickhouseNodeResponse> {
    return fm.fetchRequest<AddClickhouseNodeResponse>(`/api/clickhouse/nodes/add`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static GetClickhouseTopology(this:void, req: GetClickhouseTopologyRequest, initReq?: fm.InitReq): Promise<GetClickhouseTopologyResponse> {
    return fm.fetchRequest<GetClickhouseTopologyResponse>(`/api/clickhouse/topology`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static ListClickhouseDatabases(this:void, req: ListClickhouseDatabasesRequest, initReq?: fm.InitReq): Promise<ListClickhouseDatabasesResponse> {
    return fm.fetchRequest<ListClickhouseDatabasesResponse>(`/api/clickhouse/database/list`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static CreateClickhouseDatabase(this:void, req: CreateClickhouseDatabaseRequest, initReq?: fm.InitReq): Promise<CreateClickhouseDatabaseResponse> {
    return fm.fetchRequest<CreateClickhouseDatabaseResponse>(`/api/clickhouse/database/create`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static DeleteClickhouseDatabase(this:void, req: DeleteClickhouseDatabaseRequest, initReq?: fm.InitReq): Promise<DeleteClickhouseDatabaseResponse> {
    return fm.fetchRequest<DeleteClickhouseDatabaseResponse>(`/api/clickhouse/database/delete`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
}