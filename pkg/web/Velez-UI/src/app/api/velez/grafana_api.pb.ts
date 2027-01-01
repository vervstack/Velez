/* eslint-disable */
// @ts-nocheck

/**
 * This file is a generated Typescript file for GRPC Gateway, DO NOT MODIFY
 */

import * as fm from "./fetch.pb";
import * as GoogleProtobufTimestamp from "./google/protobuf/timestamp.pb";
import * as VelezApiVelezCommon from "./velez_common.pb";


export type GrafanaInstance = {
  name?: string;
  serviceName?: string;
  port?: number;
  exposedPort?: number;
  status?: string;
  createdAt?: GoogleProtobufTimestamp.Timestamp;
  displayName?: string;
  browserUrl?: string;
};

export type CreateGrafanaInstanceRequest = {
  name?: string;
  box?: string;
  isPortPublished?: boolean;
  port?: number;
  ownerService?: string;
  includeLoki?: boolean;
  includeVictoriaMetrics?: boolean;
  includeTempo?: boolean;
  includeAlloy?: boolean;
};

export type CreateGrafanaInstanceResponse = {
  entityId?: string;
  action?: string;
};

export type CreateGrafanaInstance = Record<string, never>;

export type ListGrafanaInstancesRequest = Record<string, never>;

export type ListGrafanaInstancesResponse = {
  instances?: GrafanaInstance[];
  total?: number;
  provisioning?: VelezApiVelezCommon.ProvisioningTask[];
};

export type ListGrafanaInstances = Record<string, never>;

export type DropGrafanaInstanceRequest = {
  name?: string;
};

export type DropGrafanaInstanceResponse = {
  entityId?: string;
  action?: string;
};

export type DropGrafanaInstance = Record<string, never>;

export type GetGrafanaInstanceCredentialsRequest = {
  name?: string;
};

export type GetGrafanaInstanceCredentialsResponse = {
  adminUsername?: string;
  adminPassword?: string;
  internalEndpoint?: string;
  externalEndpoint?: string;
  browserUrl?: string;
  vpnEndpoint?: string;
};

export type GetGrafanaInstanceCredentials = Record<string, never>;

export class GrafanaAPI {
  static CreateGrafanaInstance(this:void, req: CreateGrafanaInstanceRequest, initReq?: fm.InitReq): Promise<CreateGrafanaInstanceResponse> {
    return fm.fetchRequest<CreateGrafanaInstanceResponse>(`/api/grafana/create`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static ListGrafanaInstances(this:void, req: ListGrafanaInstancesRequest, initReq?: fm.InitReq): Promise<ListGrafanaInstancesResponse> {
    return fm.fetchRequest<ListGrafanaInstancesResponse>(`/api/grafana/list`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static DropGrafanaInstance(this:void, req: DropGrafanaInstanceRequest, initReq?: fm.InitReq): Promise<DropGrafanaInstanceResponse> {
    return fm.fetchRequest<DropGrafanaInstanceResponse>(`/api/grafana/drop`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static GetGrafanaInstanceCredentials(this:void, req: GetGrafanaInstanceCredentialsRequest, initReq?: fm.InitReq): Promise<GetGrafanaInstanceCredentialsResponse> {
    return fm.fetchRequest<GetGrafanaInstanceCredentialsResponse>(`/api/grafana/${req.name}/credentials?${fm.renderURLSearchParams(req, ["name"])}`, {...initReq, method: "GET"});
  }
}