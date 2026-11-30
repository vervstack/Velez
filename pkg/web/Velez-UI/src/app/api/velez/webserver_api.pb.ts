/* eslint-disable */
// @ts-nocheck

/**
 * This file is a generated Typescript file for GRPC Gateway, DO NOT MODIFY
 */

import * as fm from "./fetch.pb";
import * as GoogleProtobufTimestamp from "./google/protobuf/timestamp.pb";
import * as VelezApiVelezCommon from "./velez_common.pb";


export type WebServer = {
  name?: string;
  image?: string;
  httpPort?: number;
  httpsPort?: number;
  status?: string;
  createdAt?: GoogleProtobufTimestamp.Timestamp;
  environment?: string;
  isAdopted?: boolean;
  isAdoptionPending?: boolean;
};

export type CreateWebServerRequest = {
  name?: string;
  image?: string;
  httpPort?: number;
  httpsPort?: number;
  environment?: string;
};

export type CreateWebServerResponse = {
  entityId?: string;
  action?: string;
};

export type CreateWebServer = Record<string, never>;

export type ListWebServersRequest = {
  paging?: VelezApiVelezCommon.Paging;
};

export type ListWebServersResponse = {
  instances?: WebServer[];
  total?: string;
  provisioning?: VelezApiVelezCommon.ProvisioningTask[];
};

export type ListWebServers = Record<string, never>;

export type GetWebServerRequest = {
  name?: string;
};

export type GetWebServerResponse = {
  instance?: WebServer;
};

export type GetWebServer = Record<string, never>;

export type ReloadWebServerRequest = {
  name?: string;
};

export type ReloadWebServerResponse = {
  isReloaded?: boolean;
  validatorOutput?: string;
};

export type ReloadWebServer = Record<string, never>;

export type DropWebServerRequest = {
  name?: string;
};

export type DropWebServerResponse = {
  entityId?: string;
  action?: string;
};

export type DropWebServer = Record<string, never>;

export type OnboardWebServerRequest = {
  containerName?: string;
  name?: string;
  environment?: string;
  restartNow?: boolean;
};

export type OnboardWebServerResponse = {
  name?: string;
  entityId?: string;
  action?: string;
};

export type OnboardWebServer = Record<string, never>;

export type ApplyWebServerOnboardingRequest = {
  name?: string;
};

export type ApplyWebServerOnboardingResponse = {
  entityId?: string;
  action?: string;
};

export type ApplyWebServerOnboarding = Record<string, never>;

export class WebServerAPI {
  static CreateWebServer(this:void, req: CreateWebServerRequest, initReq?: fm.InitReq): Promise<CreateWebServerResponse> {
    return fm.fetchRequest<CreateWebServerResponse>(`/api/webserver/create`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static OnboardWebServer(this:void, req: OnboardWebServerRequest, initReq?: fm.InitReq): Promise<OnboardWebServerResponse> {
    return fm.fetchRequest<OnboardWebServerResponse>(`/api/webserver/onboard`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static ApplyWebServerOnboarding(this:void, req: ApplyWebServerOnboardingRequest, initReq?: fm.InitReq): Promise<ApplyWebServerOnboardingResponse> {
    return fm.fetchRequest<ApplyWebServerOnboardingResponse>(`/api/webserver/onboard/apply`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static ListWebServers(this:void, req: ListWebServersRequest, initReq?: fm.InitReq): Promise<ListWebServersResponse> {
    return fm.fetchRequest<ListWebServersResponse>(`/api/webserver/list`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static GetWebServer(this:void, req: GetWebServerRequest, initReq?: fm.InitReq): Promise<GetWebServerResponse> {
    return fm.fetchRequest<GetWebServerResponse>(`/api/webserver/get`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static ReloadWebServer(this:void, req: ReloadWebServerRequest, initReq?: fm.InitReq): Promise<ReloadWebServerResponse> {
    return fm.fetchRequest<ReloadWebServerResponse>(`/api/webserver/reload`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static DropWebServer(this:void, req: DropWebServerRequest, initReq?: fm.InitReq): Promise<DropWebServerResponse> {
    return fm.fetchRequest<DropWebServerResponse>(`/api/webserver/drop`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
}