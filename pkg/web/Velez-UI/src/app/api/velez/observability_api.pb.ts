/* eslint-disable */
// @ts-nocheck

/**
 * This file is a generated Typescript file for GRPC Gateway, DO NOT MODIFY
 */

import * as fm from "./fetch.pb";


export enum ObservabilitySignalState {
  OBSERVABILITY_SIGNAL_STATE_UNSPECIFIED = "OBSERVABILITY_SIGNAL_STATE_UNSPECIFIED",
  OBSERVABILITY_SIGNAL_STATE_UNLOCKED = "OBSERVABILITY_SIGNAL_STATE_UNLOCKED",
  OBSERVABILITY_SIGNAL_STATE_SIGNAL_DISABLED = "OBSERVABILITY_SIGNAL_STATE_SIGNAL_DISABLED",
  OBSERVABILITY_SIGNAL_STATE_NOT_LINKED = "OBSERVABILITY_SIGNAL_STATE_NOT_LINKED",
}

export type ObservabilityToolLink = {
  source?: string;
  serviceName?: string;
  externalUrl?: string;
  browserUrl?: string;
};

export type LogScrapePolicy = {
  scrapeByDefault?: boolean;
  allow?: string[];
  deny?: string[];
};

export type ObservabilityUrlTemplates = {
  defaultUrl?: string;
  typeOverrides?: Record<string, string>;
};

export type ObservabilityConfig = {
  grafanaLink?: ObservabilityToolLink;
  metricsLink?: ObservabilityToolLink;
  tracesLink?: ObservabilityToolLink;
  logsLink?: ObservabilityToolLink;
  metricsTemplates?: ObservabilityUrlTemplates;
  logsTemplates?: ObservabilityUrlTemplates;
  tracesTemplates?: ObservabilityUrlTemplates;
  logScrape?: LogScrapePolicy;
};

export type UpdateObservabilityConfigRequest = {
  config?: ObservabilityConfig;
};

export type UpdateObservabilityConfigResponse = {
  config?: ObservabilityConfig;
  entityId?: string;
  action?: string;
};

export type UpdateObservabilityConfig = Record<string, never>;

export type PingObservabilityTargetRequest = {
  url?: string;
  kind?: string;
};

export type PingObservabilityTargetResponse = {
  ok?: boolean;
  message?: string;
  checkedUrl?: string;
};

export type PingObservabilityTarget = Record<string, never>;

export type ObservabilitySignal = {
  state?: ObservabilitySignalState;
  url?: string;
  reason?: string;
  tooltip?: string;
  scrapingEnabled?: boolean;
  scrapeRuleSummary?: string;
};

export type ServiceObservability = {
  logs?: ObservabilitySignal;
  metrics?: ObservabilitySignal;
  traces?: ObservabilitySignal;
  grafanaBrowserUrl?: string;
  metricsPort?: number;
};

export type GetObservabilityConfigRequest = Record<string, never>;

export type GetObservabilityConfigResponse = {
  config?: ObservabilityConfig;
};

export type GetObservabilityConfig = Record<string, never>;

export type GetServiceObservabilityRequest = {
  serviceKey?: string;
};

export type GetServiceObservabilityResponse = {
  observability?: ServiceObservability;
};

export type GetServiceObservability = Record<string, never>;

export type UpdateServiceObservabilityRequest = {
  serviceKey?: string;
  clearGrafanaOverride?: boolean;
  grafanaLink?: ObservabilityToolLink;
  metricsPortEnabled?: boolean;
  clearMetricsOverride?: boolean;
  metricsPort?: number;
  metricsPath?: string;
  logScrapeEnabled?: boolean;
};

export type UpdateServiceObservabilityResponse = {
  observability?: ServiceObservability;
  config?: ObservabilityConfig;
  entityId?: string;
  action?: string;
};

export type UpdateServiceObservability = Record<string, never>;

export type SetPostgresMetricsExporterRequest = {
  postgresServiceName?: string;
  enabled?: boolean;
};

export type SetPostgresMetricsExporterResponse = {
  entityId?: string;
  action?: string;
};

export type SetPostgresMetricsExporter = Record<string, never>;

export class ObservabilityAPI {
  static GetObservabilityConfig(this:void, req: GetObservabilityConfigRequest, initReq?: fm.InitReq): Promise<GetObservabilityConfigResponse> {
    return fm.fetchRequest<GetObservabilityConfigResponse>(`/api/observability/config?${fm.renderURLSearchParams(req, [])}`, {...initReq, method: "GET"});
  }
  static UpdateObservabilityConfig(this:void, req: UpdateObservabilityConfigRequest, initReq?: fm.InitReq): Promise<UpdateObservabilityConfigResponse> {
    return fm.fetchRequest<UpdateObservabilityConfigResponse>(`/api/observability/config/update`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static PingObservabilityTarget(this:void, req: PingObservabilityTargetRequest, initReq?: fm.InitReq): Promise<PingObservabilityTargetResponse> {
    return fm.fetchRequest<PingObservabilityTargetResponse>(`/api/observability/ping`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static GetServiceObservability(this:void, req: GetServiceObservabilityRequest, initReq?: fm.InitReq): Promise<GetServiceObservabilityResponse> {
    return fm.fetchRequest<GetServiceObservabilityResponse>(`/api/observability/service/${req.serviceKey}?${fm.renderURLSearchParams(req, ["serviceKey"])}`, {...initReq, method: "GET"});
  }
  static UpdateServiceObservability(this:void, req: UpdateServiceObservabilityRequest, initReq?: fm.InitReq): Promise<UpdateServiceObservabilityResponse> {
    return fm.fetchRequest<UpdateServiceObservabilityResponse>(`/api/observability/service/update`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static SetPostgresMetricsExporter(this:void, req: SetPostgresMetricsExporterRequest, initReq?: fm.InitReq): Promise<SetPostgresMetricsExporterResponse> {
    return fm.fetchRequest<SetPostgresMetricsExporterResponse>(`/api/observability/postgres/metrics`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
}