/* eslint-disable */
// @ts-nocheck

/**
 * This file is a generated Typescript file for GRPC Gateway, DO NOT MODIFY
 */

import * as fm from "./fetch.pb";
import * as GoogleProtobufTimestamp from "./google/protobuf/timestamp.pb";
import * as VelezApiVelezCommon from "./velez_common.pb";


export enum OnboardPreviewStatus {
  ONBOARD_PREVIEW_STATUS_UNSPECIFIED = "ONBOARD_PREVIEW_STATUS_UNSPECIFIED",
  ONBOARD_PREVIEW_STATUS_MAPPED = "ONBOARD_PREVIEW_STATUS_MAPPED",
  ONBOARD_PREVIEW_STATUS_KEPT_NOT_DECLARABLE = "ONBOARD_PREVIEW_STATUS_KEPT_NOT_DECLARABLE",
  ONBOARD_PREVIEW_STATUS_UNSUPPORTED = "ONBOARD_PREVIEW_STATUS_UNSUPPORTED",
  ONBOARD_PREVIEW_STATUS_EPHEMERAL = "ONBOARD_PREVIEW_STATUS_EPHEMERAL",
  ONBOARD_PREVIEW_STATUS_NOT_EXPORTED = "ONBOARD_PREVIEW_STATUS_NOT_EXPORTED",
}

export enum WebServerConfigSaveMode {
  WEB_SERVER_CONFIG_SAVE_MODE_UNSPECIFIED = "WEB_SERVER_CONFIG_SAVE_MODE_UNSPECIFIED",
  WEB_SERVER_CONFIG_SAVE_MODE_VALIDATE = "WEB_SERVER_CONFIG_SAVE_MODE_VALIDATE",
  WEB_SERVER_CONFIG_SAVE_MODE_APPLY = "WEB_SERVER_CONFIG_SAVE_MODE_APPLY",
}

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
  livenessProbe?: VelezApiVelezCommon.Probe;
  readinessProbe?: VelezApiVelezCommon.Probe;
};

export type OnboardWebServerResponse = {
  name?: string;
  entityId?: string;
  action?: string;
};

export type OnboardWebServer = Record<string, never>;

export type OnboardPreviewBlock = {
  kind?: string;
  title?: string;
  summary?: string;
  status?: OnboardPreviewStatus;
  fieldPath?: string;
  targetSummary?: string;
  containerJsonPath?: string;
  hint?: string;
};

export type GetOnboardPreviewRequest = {
  containerName?: string;
  environment?: string;
  livenessProbe?: VelezApiVelezCommon.Probe;
  readinessProbe?: VelezApiVelezCommon.Probe;
};

export type GetOnboardPreviewResponse = {
  blocks?: OnboardPreviewBlock[];
  targetYaml?: string;
};

export type GetOnboardPreview = Record<string, never>;

export type ApplyWebServerOnboardingRequest = {
  name?: string;
};

export type ApplyWebServerOnboardingResponse = {
  entityId?: string;
  action?: string;
};

export type ApplyWebServerOnboarding = Record<string, never>;

export type WebServerConfigFile = {
  fileName?: string;
  isEnabled?: boolean;
  isBase?: boolean;
};

export type ListWebServerConfigsRequest = {
  name?: string;
};

export type ListWebServerConfigsResponse = {
  files?: WebServerConfigFile[];
};

export type ListWebServerConfigs = Record<string, never>;

export type GetWebServerConfigRequest = {
  name?: string;
  fileName?: string;
};

export type GetWebServerConfigResponse = {
  content?: string;
};

export type GetWebServerConfig = Record<string, never>;

export type PutWebServerConfigRequest = {
  name?: string;
  fileName?: string;
  content?: string;
  saveMode?: WebServerConfigSaveMode;
};

export type PutWebServerConfigResponse = {
  isSaved?: boolean;
  validatorOutput?: string;
};

export type PutWebServerConfig = Record<string, never>;

export type CreateWebServerSiteRequest = {
  name?: string;
  fileName?: string;
  content?: string;
};

export type CreateWebServerSiteResponse = {
  isCreated?: boolean;
};

export type CreateWebServerSite = Record<string, never>;

export type SetWebServerSiteEnabledRequest = {
  name?: string;
  fileName?: string;
  isEnabled?: boolean;
};

export type SetWebServerSiteEnabledResponse = {
  isEnabled?: boolean;
};

export type SetWebServerSiteEnabled = Record<string, never>;

export type EnableAcmeCertsRequest = {
  name?: string;
  domains?: string[];
  email?: string;
  environment?: string;
  server?: string;
};

export type EnableAcmeCertsResponse = {
  cronName?: string;
};

export type EnableAcmeCerts = Record<string, never>;

export type DisableAcmeCertsRequest = {
  name?: string;
  environment?: string;
};

export type DisableAcmeCertsResponse = Record<string, never>;

export type DisableAcmeCerts = Record<string, never>;

export type EnableAcmeDnsCertsRequest = {
  name?: string;
  domains?: string[];
  email?: string;
  environment?: string;
  server?: string;
  dmsInstance?: string;
  hookBaseUrl?: string;
  propagationSeconds?: number;
  schedule?: string;
};

export type EnableAcmeDnsCertsResponse = {
  cronName?: string;
  certDirectory?: string;
};

export type EnableAcmeDnsCerts = Record<string, never>;

export class WebServerAPI {
  static CreateWebServer(this:void, req: CreateWebServerRequest, initReq?: fm.InitReq): Promise<CreateWebServerResponse> {
    return fm.fetchRequest<CreateWebServerResponse>(`/api/webserver/create`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static OnboardWebServer(this:void, req: OnboardWebServerRequest, initReq?: fm.InitReq): Promise<OnboardWebServerResponse> {
    return fm.fetchRequest<OnboardWebServerResponse>(`/api/webserver/onboard`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static GetOnboardPreview(this:void, req: GetOnboardPreviewRequest, initReq?: fm.InitReq): Promise<GetOnboardPreviewResponse> {
    return fm.fetchRequest<GetOnboardPreviewResponse>(`/api/webserver/onboard/preview`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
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
  static EnableAcmeCerts(this:void, req: EnableAcmeCertsRequest, initReq?: fm.InitReq): Promise<EnableAcmeCertsResponse> {
    return fm.fetchRequest<EnableAcmeCertsResponse>(`/api/webserver/acme/enable`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static EnableAcmeDnsCerts(this:void, req: EnableAcmeDnsCertsRequest, initReq?: fm.InitReq): Promise<EnableAcmeDnsCertsResponse> {
    return fm.fetchRequest<EnableAcmeDnsCertsResponse>(`/api/webserver/acme/dns/enable`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static DisableAcmeCerts(this:void, req: DisableAcmeCertsRequest, initReq?: fm.InitReq): Promise<DisableAcmeCertsResponse> {
    return fm.fetchRequest<DisableAcmeCertsResponse>(`/api/webserver/acme/disable`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static DropWebServer(this:void, req: DropWebServerRequest, initReq?: fm.InitReq): Promise<DropWebServerResponse> {
    return fm.fetchRequest<DropWebServerResponse>(`/api/webserver/drop`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static ListWebServerConfigs(this:void, req: ListWebServerConfigsRequest, initReq?: fm.InitReq): Promise<ListWebServerConfigsResponse> {
    return fm.fetchRequest<ListWebServerConfigsResponse>(`/api/webserver/configs/list`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static GetWebServerConfig(this:void, req: GetWebServerConfigRequest, initReq?: fm.InitReq): Promise<GetWebServerConfigResponse> {
    return fm.fetchRequest<GetWebServerConfigResponse>(`/api/webserver/configs/get`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static PutWebServerConfig(this:void, req: PutWebServerConfigRequest, initReq?: fm.InitReq): Promise<PutWebServerConfigResponse> {
    return fm.fetchRequest<PutWebServerConfigResponse>(`/api/webserver/configs/put`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static CreateWebServerSite(this:void, req: CreateWebServerSiteRequest, initReq?: fm.InitReq): Promise<CreateWebServerSiteResponse> {
    return fm.fetchRequest<CreateWebServerSiteResponse>(`/api/webserver/configs/create_site`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static SetWebServerSiteEnabled(this:void, req: SetWebServerSiteEnabledRequest, initReq?: fm.InitReq): Promise<SetWebServerSiteEnabledResponse> {
    return fm.fetchRequest<SetWebServerSiteEnabledResponse>(`/api/webserver/configs/set_site_enabled`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
}