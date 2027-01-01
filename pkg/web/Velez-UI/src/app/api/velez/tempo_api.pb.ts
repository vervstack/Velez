/* eslint-disable */
// @ts-nocheck

/**
 * This file is a generated Typescript file for GRPC Gateway, DO NOT MODIFY
 */

import * as fm from "./fetch.pb";
import * as GoogleProtobufTimestamp from "./google/protobuf/timestamp.pb";
import * as VelezApiVelezCommon from "./velez_common.pb";


export type TempoInstance = {
  name?: string;
  serviceName?: string;
  port?: number;
  exposedPort?: number;
  status?: string;
  createdAt?: GoogleProtobufTimestamp.Timestamp;
  displayName?: string;
};

export type CreateTempoInstanceRequest = {
  name?: string;
  box?: string;
  isPortPublished?: boolean;
  port?: number;
  ownerService?: string;
};

export type CreateTempoInstanceResponse = {
  entityId?: string;
  action?: string;
};

export type CreateTempoInstance = Record<string, never>;

export type ListTempoInstancesRequest = Record<string, never>;

export type ListTempoInstancesResponse = {
  instances?: TempoInstance[];
  total?: number;
  provisioning?: VelezApiVelezCommon.ProvisioningTask[];
};

export type ListTempoInstances = Record<string, never>;

export type DropTempoInstanceRequest = {
  name?: string;
};

export type DropTempoInstanceResponse = {
  entityId?: string;
  action?: string;
};

export type DropTempoInstance = Record<string, never>;

export type GetTempoInstanceCredentialsRequest = {
  name?: string;
};

export type GetTempoInstanceCredentialsResponse = {
  internalEndpoint?: string;
  externalEndpoint?: string;
  vpnEndpoint?: string;
  otlpGrpcEndpoint?: string;
  otlpHttpEndpoint?: string;
};

export type GetTempoInstanceCredentials = Record<string, never>;

export class TempoAPI {
  static CreateTempoInstance(this:void, req: CreateTempoInstanceRequest, initReq?: fm.InitReq): Promise<CreateTempoInstanceResponse> {
    return fm.fetchRequest<CreateTempoInstanceResponse>(`/api/tempo/create`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static ListTempoInstances(this:void, req: ListTempoInstancesRequest, initReq?: fm.InitReq): Promise<ListTempoInstancesResponse> {
    return fm.fetchRequest<ListTempoInstancesResponse>(`/api/tempo/list`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static DropTempoInstance(this:void, req: DropTempoInstanceRequest, initReq?: fm.InitReq): Promise<DropTempoInstanceResponse> {
    return fm.fetchRequest<DropTempoInstanceResponse>(`/api/tempo/drop`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static GetTempoInstanceCredentials(this:void, req: GetTempoInstanceCredentialsRequest, initReq?: fm.InitReq): Promise<GetTempoInstanceCredentialsResponse> {
    return fm.fetchRequest<GetTempoInstanceCredentialsResponse>(`/api/tempo/${req.name}/credentials?${fm.renderURLSearchParams(req, ["name"])}`, {...initReq, method: "GET"});
  }
}