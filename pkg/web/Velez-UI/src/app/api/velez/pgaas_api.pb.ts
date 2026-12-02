/* eslint-disable */
// @ts-nocheck

/**
 * This file is a generated Typescript file for GRPC Gateway, DO NOT MODIFY
 */

import * as fm from "./fetch.pb";
import * as GoogleProtobufTimestamp from "./google/protobuf/timestamp.pb";
import * as VelezApiVelezCommon from "./velez_common.pb";


export enum PgInstanceIsolation {
  PG_INSTANCE_ISOLATION_UNSPECIFIED = "PG_INSTANCE_ISOLATION_UNSPECIFIED",
  PG_INSTANCE_ISOLATION_SEPARATE_INSTANCE = "PG_INSTANCE_ISOLATION_SEPARATE_INSTANCE",
  PG_INSTANCE_ISOLATION_SHARED_POOL = "PG_INSTANCE_ISOLATION_SHARED_POOL",
}

export type PgInstance = {
  name?: string;
  dbName?: string;
  username?: string;
  port?: number;
  environment?: string;
  status?: string;
  ownerService?: string;
  createdAt?: GoogleProtobufTimestamp.Timestamp;
  updatedAt?: GoogleProtobufTimestamp.Timestamp;
  displayName?: string;
  exposedPort?: number;
};

export type ListPgInstancesRequest = {
  paging?: VelezApiVelezCommon.Paging;
};

export type ListPgInstancesResponse = {
  instances?: PgInstance[];
  total?: string;
  provisioning?: VelezApiVelezCommon.ProvisioningTask[];
};

export type ListPgInstances = Record<string, never>;

export type CreatePgInstanceRequest = {
  name?: string;
  environment?: string;
  box?: string;
  exposeToPort?: number;
  ownerService?: string;
  isPortPublished?: boolean;
};

export type CreatePgInstanceResponse = {
  instance?: PgInstance;
  entityId?: string;
  action?: string;
};

export type CreatePgInstance = Record<string, never>;

export type DropPgInstanceRequest = {
  name?: string;
};

export type DropPgInstanceResponse = {
  entityId?: string;
  action?: string;
};

export type DropPgInstance = Record<string, never>;

export type EnablePgReplicationRequest = {
  name?: string;
};

export type EnablePgReplicationResponse = {
  entityId?: string;
  action?: string;
};

export type EnablePgReplication = Record<string, never>;

export type SetupPgReplicationRequest = {
  sourceInstance?: string;
  targetInstance?: string;
  useSlot?: boolean;
  mode?: string;
};

export type SetupPgReplicationResponse = {
  entityId?: string;
  action?: string;
};

export type SetupPgReplication = Record<string, never>;

export type GetPgReplicationStatusRequest = {
  instance?: string;
};

export type GetPgReplicationStatusResponse = {
  isReplica?: boolean;
  replicas?: GetPgReplicationStatusReplicaStatus[];
  upstream?: string;
  inRecovery?: boolean;
  inSync?: boolean;
};

export type GetPgReplicationStatusReplicaStatus = {
  applicationName?: string;
  state?: string;
  lagBytes?: string;
  replayLagSeconds?: number;
  inSync?: boolean;
};

export type GetPgReplicationStatus = Record<string, never>;

export type ChangePgMasterRequest = {
  balancerInstance?: string;
  newMasterInstance?: string;
  oldMasterStrategy?: string;
  confirmOutOfSync?: boolean;
};

export type ChangePgMasterResponse = {
  entityId?: string;
  action?: string;
};

export type ChangePgMaster = Record<string, never>;

export type ReplicatePgDatabaseRequest = {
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

export type ReplicatePgDatabaseResponse = {
  entityId?: string;
  action?: string;
};

export type ReplicatePgDatabase = Record<string, never>;

export type PgConnection = {
  dsn?: string;
  maskedDsn?: string;
};

export type GetPgInstanceCredentialsRequest = {
  name?: string;
};

export type GetPgInstanceCredentialsResponse = {
  dbName?: string;
  username?: string;
  password?: string;
  dsn?: string;
  inNetwork?: PgConnection;
  external?: PgConnection;
};

export type GetPgInstanceCredentials = Record<string, never>;

export class PostgresAPI {
  static ListPgInstances(this:void, req: ListPgInstancesRequest, initReq?: fm.InitReq): Promise<ListPgInstancesResponse> {
    return fm.fetchRequest<ListPgInstancesResponse>(`/api/postgres/list`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static CreatePgInstance(this:void, req: CreatePgInstanceRequest, initReq?: fm.InitReq): Promise<CreatePgInstanceResponse> {
    return fm.fetchRequest<CreatePgInstanceResponse>(`/api/postgres/create`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static DropPgInstance(this:void, req: DropPgInstanceRequest, initReq?: fm.InitReq): Promise<DropPgInstanceResponse> {
    return fm.fetchRequest<DropPgInstanceResponse>(`/api/postgres/drop`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static ReplicatePgDatabase(this:void, req: ReplicatePgDatabaseRequest, initReq?: fm.InitReq): Promise<ReplicatePgDatabaseResponse> {
    return fm.fetchRequest<ReplicatePgDatabaseResponse>(`/api/postgres/replicate`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static EnablePgReplication(this:void, req: EnablePgReplicationRequest, initReq?: fm.InitReq): Promise<EnablePgReplicationResponse> {
    return fm.fetchRequest<EnablePgReplicationResponse>(`/api/postgres/enable-replication`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static SetupPgReplication(this:void, req: SetupPgReplicationRequest, initReq?: fm.InitReq): Promise<SetupPgReplicationResponse> {
    return fm.fetchRequest<SetupPgReplicationResponse>(`/api/postgres/setup-replication`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static GetPgReplicationStatus(this:void, req: GetPgReplicationStatusRequest, initReq?: fm.InitReq): Promise<GetPgReplicationStatusResponse> {
    return fm.fetchRequest<GetPgReplicationStatusResponse>(`/api/postgres/replication-status`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static ChangePgMaster(this:void, req: ChangePgMasterRequest, initReq?: fm.InitReq): Promise<ChangePgMasterResponse> {
    return fm.fetchRequest<ChangePgMasterResponse>(`/api/postgres/change-master`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static GetPgInstanceCredentials(this:void, req: GetPgInstanceCredentialsRequest, initReq?: fm.InitReq): Promise<GetPgInstanceCredentialsResponse> {
    return fm.fetchRequest<GetPgInstanceCredentialsResponse>(`/api/postgres/${req.name}/credentials?${fm.renderURLSearchParams(req, ["name"])}`, {...initReq, method: "GET"});
  }
}