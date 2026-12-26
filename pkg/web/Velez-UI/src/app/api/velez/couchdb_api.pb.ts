/* eslint-disable */
// @ts-nocheck

/**
 * This file is a generated Typescript file for GRPC Gateway, DO NOT MODIFY
 */

import * as fm from "./fetch.pb";
import * as GoogleProtobufTimestamp from "./google/protobuf/timestamp.pb";
import * as VelezApiVelezCommon from "./velez_common.pb";


export type CouchdbInstance = {
  name?: string;
  port?: number;
  exposedPort?: number;
  adminUsername?: string;
  environment?: string;
  status?: string;
  createdAt?: GoogleProtobufTimestamp.Timestamp;
  displayName?: string;
};

export type CouchdbDatabase = {
  name?: string;
  docCount?: string;
  diskSizeBytes?: string;
};

export type CreateCouchdbInstanceRequest = {
  name?: string;
  environment?: string;
  box?: string;
  adminUsername?: string;
  isPortPublished?: boolean;
  port?: number;
  ownerService?: string;
};

export type CreateCouchdbInstanceResponse = {
  entityId?: string;
  action?: string;
};

export type CreateCouchdbInstance = Record<string, never>;

export type ListCouchdbInstancesRequest = Record<string, never>;

export type ListCouchdbInstancesResponse = {
  instances?: CouchdbInstance[];
  total?: number;
  provisioning?: VelezApiVelezCommon.ProvisioningTask[];
};

export type ListCouchdbInstances = Record<string, never>;

export type DropCouchdbInstanceRequest = {
  name?: string;
};

export type DropCouchdbInstanceResponse = {
  entityId?: string;
  action?: string;
};

export type DropCouchdbInstance = Record<string, never>;

export type GetCouchdbInstanceCredentialsRequest = {
  name?: string;
};

export type GetCouchdbInstanceCredentialsResponse = {
  adminUsername?: string;
  adminPassword?: string;
  internalUrl?: string;
  externalUrl?: string;
  fauxtonUrl?: string;
  vpnUrl?: string;
  vpnFauxtonUrl?: string;
};

export type GetCouchdbInstanceCredentials = Record<string, never>;

export type ListCouchdbDatabasesRequest = {
  instanceName?: string;
};

export type ListCouchdbDatabasesResponse = {
  databases?: CouchdbDatabase[];
  total?: number;
};

export type ListCouchdbDatabases = Record<string, never>;

export type CreateCouchdbDatabaseRequest = {
  instanceName?: string;
  name?: string;
  ownerService?: string;
};

export type CreateCouchdbDatabaseResponse = Record<string, never>;

export type CreateCouchdbDatabase = Record<string, never>;

export type DeleteCouchdbDatabaseRequest = {
  instanceName?: string;
  name?: string;
};

export type DeleteCouchdbDatabaseResponse = Record<string, never>;

export type DeleteCouchdbDatabase = Record<string, never>;

export type SetupCouchdbReplicationRequest = {
  targetInstance?: string;
  sourceUrl?: string;
  sourceUsername?: string;
  sourcePassword?: string;
  replicateSecurity?: boolean;
  databases?: string[];
};

export type SetupCouchdbReplicationResponse = {
  entityId?: string;
};

export type SetupCouchdbReplication = Record<string, never>;

export type GetCouchdbReplicationStatusRequest = {
  targetInstance?: string;
};

export type GetCouchdbReplicationStatusResponse = {
  configured?: boolean;
  sourceUrl?: string;
  replicateSecurity?: boolean;
  databases?: GetCouchdbReplicationStatusDatabaseStatus[];
  inSync?: boolean;
  lastError?: string;
};

export type GetCouchdbReplicationStatusDatabaseStatus = {
  name?: string;
  sourceDocCount?: string;
  targetDocCount?: string;
  replicationConfigured?: boolean;
  replicationState?: string;
  securityInSync?: boolean;
};

export type GetCouchdbReplicationStatus = Record<string, never>;

export type DeleteCouchdbReplicationRequest = {
  targetInstance?: string;
};

export type DeleteCouchdbReplicationResponse = {
  entityId?: string;
};

export type DeleteCouchdbReplication = Record<string, never>;

export class CouchdbAPI {
  static CreateCouchdbInstance(this:void, req: CreateCouchdbInstanceRequest, initReq?: fm.InitReq): Promise<CreateCouchdbInstanceResponse> {
    return fm.fetchRequest<CreateCouchdbInstanceResponse>(`/api/couchdb/create`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static ListCouchdbInstances(this:void, req: ListCouchdbInstancesRequest, initReq?: fm.InitReq): Promise<ListCouchdbInstancesResponse> {
    return fm.fetchRequest<ListCouchdbInstancesResponse>(`/api/couchdb/list`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static DropCouchdbInstance(this:void, req: DropCouchdbInstanceRequest, initReq?: fm.InitReq): Promise<DropCouchdbInstanceResponse> {
    return fm.fetchRequest<DropCouchdbInstanceResponse>(`/api/couchdb/drop`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static GetCouchdbInstanceCredentials(this:void, req: GetCouchdbInstanceCredentialsRequest, initReq?: fm.InitReq): Promise<GetCouchdbInstanceCredentialsResponse> {
    return fm.fetchRequest<GetCouchdbInstanceCredentialsResponse>(`/api/couchdb/${req.name}/credentials?${fm.renderURLSearchParams(req, ["name"])}`, {...initReq, method: "GET"});
  }
  static ListCouchdbDatabases(this:void, req: ListCouchdbDatabasesRequest, initReq?: fm.InitReq): Promise<ListCouchdbDatabasesResponse> {
    return fm.fetchRequest<ListCouchdbDatabasesResponse>(`/api/couchdb/database/list`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static CreateCouchdbDatabase(this:void, req: CreateCouchdbDatabaseRequest, initReq?: fm.InitReq): Promise<CreateCouchdbDatabaseResponse> {
    return fm.fetchRequest<CreateCouchdbDatabaseResponse>(`/api/couchdb/database/create`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static DeleteCouchdbDatabase(this:void, req: DeleteCouchdbDatabaseRequest, initReq?: fm.InitReq): Promise<DeleteCouchdbDatabaseResponse> {
    return fm.fetchRequest<DeleteCouchdbDatabaseResponse>(`/api/couchdb/database/delete`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static SetupCouchdbReplication(this:void, req: SetupCouchdbReplicationRequest, initReq?: fm.InitReq): Promise<SetupCouchdbReplicationResponse> {
    return fm.fetchRequest<SetupCouchdbReplicationResponse>(`/api/couchdb/replication/setup`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static GetCouchdbReplicationStatus(this:void, req: GetCouchdbReplicationStatusRequest, initReq?: fm.InitReq): Promise<GetCouchdbReplicationStatusResponse> {
    return fm.fetchRequest<GetCouchdbReplicationStatusResponse>(`/api/couchdb/replication/status`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static DeleteCouchdbReplication(this:void, req: DeleteCouchdbReplicationRequest, initReq?: fm.InitReq): Promise<DeleteCouchdbReplicationResponse> {
    return fm.fetchRequest<DeleteCouchdbReplicationResponse>(`/api/couchdb/replication/delete`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
}