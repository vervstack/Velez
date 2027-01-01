/* eslint-disable */
// @ts-nocheck

/**
 * This file is a generated Typescript file for GRPC Gateway, DO NOT MODIFY
 */

import * as fm from "./fetch.pb";
import * as GoogleProtobufTimestamp from "./google/protobuf/timestamp.pb";
import * as VelezApiVelezCommon from "./velez_common.pb";


export type VictoriaMetricsInstance = {
  name?: string;
  serviceName?: string;
  port?: number;
  exposedPort?: number;
  status?: string;
  createdAt?: GoogleProtobufTimestamp.Timestamp;
  displayName?: string;
};

export type CreateVictoriaMetricsInstanceRequest = {
  name?: string;
  box?: string;
  isPortPublished?: boolean;
  port?: number;
  ownerService?: string;
};

export type CreateVictoriaMetricsInstanceResponse = {
  entityId?: string;
  action?: string;
};

export type CreateVictoriaMetricsInstance = Record<string, never>;

export type ListVictoriaMetricsInstancesRequest = Record<string, never>;

export type ListVictoriaMetricsInstancesResponse = {
  instances?: VictoriaMetricsInstance[];
  total?: number;
  provisioning?: VelezApiVelezCommon.ProvisioningTask[];
};

export type ListVictoriaMetricsInstances = Record<string, never>;

export type DropVictoriaMetricsInstanceRequest = {
  name?: string;
};

export type DropVictoriaMetricsInstanceResponse = {
  entityId?: string;
  action?: string;
};

export type DropVictoriaMetricsInstance = Record<string, never>;

export type GetVictoriaMetricsInstanceCredentialsRequest = {
  name?: string;
};

export type GetVictoriaMetricsInstanceCredentialsResponse = {
  internalEndpoint?: string;
  externalEndpoint?: string;
  vpnEndpoint?: string;
};

export type GetVictoriaMetricsInstanceCredentials = Record<string, never>;

export class VictoriaMetricsAPI {
  static CreateVictoriaMetricsInstance(this:void, req: CreateVictoriaMetricsInstanceRequest, initReq?: fm.InitReq): Promise<CreateVictoriaMetricsInstanceResponse> {
    return fm.fetchRequest<CreateVictoriaMetricsInstanceResponse>(`/api/victoria_metrics/create`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static ListVictoriaMetricsInstances(this:void, req: ListVictoriaMetricsInstancesRequest, initReq?: fm.InitReq): Promise<ListVictoriaMetricsInstancesResponse> {
    return fm.fetchRequest<ListVictoriaMetricsInstancesResponse>(`/api/victoria_metrics/list`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static DropVictoriaMetricsInstance(this:void, req: DropVictoriaMetricsInstanceRequest, initReq?: fm.InitReq): Promise<DropVictoriaMetricsInstanceResponse> {
    return fm.fetchRequest<DropVictoriaMetricsInstanceResponse>(`/api/victoria_metrics/drop`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static GetVictoriaMetricsInstanceCredentials(this:void, req: GetVictoriaMetricsInstanceCredentialsRequest, initReq?: fm.InitReq): Promise<GetVictoriaMetricsInstanceCredentialsResponse> {
    return fm.fetchRequest<GetVictoriaMetricsInstanceCredentialsResponse>(`/api/victoria_metrics/${req.name}/credentials?${fm.renderURLSearchParams(req, ["name"])}`, {...initReq, method: "GET"});
  }
}