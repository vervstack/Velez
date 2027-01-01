/* eslint-disable */
// @ts-nocheck

/**
 * This file is a generated Typescript file for GRPC Gateway, DO NOT MODIFY
 */

import * as fm from "./fetch.pb";
import * as GoogleProtobufTimestamp from "./google/protobuf/timestamp.pb";
import * as VelezApiVelezCommon from "./velez_common.pb";


export type LokiInstance = {
  name?: string;
  serviceName?: string;
  port?: number;
  exposedPort?: number;
  status?: string;
  createdAt?: GoogleProtobufTimestamp.Timestamp;
  displayName?: string;
};

export type CreateLokiInstanceRequest = {
  name?: string;
  box?: string;
  isPortPublished?: boolean;
  port?: number;
  ownerService?: string;
};

export type CreateLokiInstanceResponse = {
  entityId?: string;
  action?: string;
};

export type CreateLokiInstance = Record<string, never>;

export type ListLokiInstancesRequest = Record<string, never>;

export type ListLokiInstancesResponse = {
  instances?: LokiInstance[];
  total?: number;
  provisioning?: VelezApiVelezCommon.ProvisioningTask[];
};

export type ListLokiInstances = Record<string, never>;

export type DropLokiInstanceRequest = {
  name?: string;
};

export type DropLokiInstanceResponse = {
  entityId?: string;
  action?: string;
};

export type DropLokiInstance = Record<string, never>;

export type GetLokiInstanceCredentialsRequest = {
  name?: string;
};

export type GetLokiInstanceCredentialsResponse = {
  internalEndpoint?: string;
  externalEndpoint?: string;
  vpnEndpoint?: string;
};

export type GetLokiInstanceCredentials = Record<string, never>;

export class LokiAPI {
  static CreateLokiInstance(this:void, req: CreateLokiInstanceRequest, initReq?: fm.InitReq): Promise<CreateLokiInstanceResponse> {
    return fm.fetchRequest<CreateLokiInstanceResponse>(`/api/loki/create`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static ListLokiInstances(this:void, req: ListLokiInstancesRequest, initReq?: fm.InitReq): Promise<ListLokiInstancesResponse> {
    return fm.fetchRequest<ListLokiInstancesResponse>(`/api/loki/list`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static DropLokiInstance(this:void, req: DropLokiInstanceRequest, initReq?: fm.InitReq): Promise<DropLokiInstanceResponse> {
    return fm.fetchRequest<DropLokiInstanceResponse>(`/api/loki/drop`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static GetLokiInstanceCredentials(this:void, req: GetLokiInstanceCredentialsRequest, initReq?: fm.InitReq): Promise<GetLokiInstanceCredentialsResponse> {
    return fm.fetchRequest<GetLokiInstanceCredentialsResponse>(`/api/loki/${req.name}/credentials?${fm.renderURLSearchParams(req, ["name"])}`, {...initReq, method: "GET"});
  }
}