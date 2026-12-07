/* eslint-disable */
// @ts-nocheck

/**
 * This file is a generated Typescript file for GRPC Gateway, DO NOT MODIFY
 */

import * as fm from "./fetch.pb";
import * as GoogleProtobufTimestamp from "./google/protobuf/timestamp.pb";
import * as VelezApiVelezCommon from "./velez_common.pb";

type Absent<T, K extends keyof T> = { [k in Exclude<keyof T, K>]?: undefined };

type OneOf<T> =
  | { [k in keyof T]?: undefined }
  | (keyof T extends infer K
      ? K extends string & keyof T
        ? { [k in K]: T[K] } & Absent<T, K>
        : never
      : never);

export enum RunnerProvider {
  RUNNER_PROVIDER_UNSPECIFIED = "RUNNER_PROVIDER_UNSPECIFIED",
  GITHUB = "GITHUB",
  GITLAB = "GITLAB",
}

export enum RunnerScope {
  RUNNER_SCOPE_UNSPECIFIED = "RUNNER_SCOPE_UNSPECIFIED",
  REPO = "REPO",
  ORG = "ORG",
}

export enum RunnerPullPolicy {
  RUNNER_PULL_POLICY_UNSPECIFIED = "RUNNER_PULL_POLICY_UNSPECIFIED",
  RUNNER_PULL_POLICY_ALWAYS = "RUNNER_PULL_POLICY_ALWAYS",
  RUNNER_PULL_POLICY_IF_NOT_PRESENT = "RUNNER_PULL_POLICY_IF_NOT_PRESENT",
  RUNNER_PULL_POLICY_NEVER = "RUNNER_PULL_POLICY_NEVER",
}

export enum RunnerLogLevel {
  RUNNER_LOG_LEVEL_UNSPECIFIED = "RUNNER_LOG_LEVEL_UNSPECIFIED",
  RUNNER_LOG_LEVEL_DEBUG = "RUNNER_LOG_LEVEL_DEBUG",
  RUNNER_LOG_LEVEL_INFO = "RUNNER_LOG_LEVEL_INFO",
  RUNNER_LOG_LEVEL_WARN = "RUNNER_LOG_LEVEL_WARN",
  RUNNER_LOG_LEVEL_ERROR = "RUNNER_LOG_LEVEL_ERROR",
  RUNNER_LOG_LEVEL_FATAL = "RUNNER_LOG_LEVEL_FATAL",
  RUNNER_LOG_LEVEL_PANIC = "RUNNER_LOG_LEVEL_PANIC",
}

export type RunnerPullPolicies = {
  values?: RunnerPullPolicy[];
};

export type Runner = {
  name?: string;
  provider?: RunnerProvider;
  scope?: RunnerScope;
  target?: string;
  labels?: string[];
  environment?: string;
  status?: string;
  createdAt?: GoogleProtobufTimestamp.Timestamp;
  updatedAt?: GoogleProtobufTimestamp.Timestamp;
  isBuildkitEnabled?: boolean;
  dindName?: string;
};

export type ListRunnersRequest = {
  paging?: VelezApiVelezCommon.Paging;
};

export type ListRunnersResponse = {
  runners?: Runner[];
  total?: string;
  provisioning?: VelezApiVelezCommon.ProvisioningTask[];
};

export type ListRunners = Record<string, never>;

export type ValidateRunnerCredentialsRequest = {
  scope?: RunnerScope;
  target?: string;
  github?: GithubConfig;
};

export type ValidateRunnerCredentialsResponse = Record<string, never>;

export type ValidateRunnerCredentials = Record<string, never>;

type BaseCreateRunnerRequest = {
  name?: string;
  scope?: RunnerScope;
  target?: string;
  labels?: string[];
  isBuildkitEnabled?: boolean;environment?: string;dockerSocketAddress?: string;dindName?: string;
};

export type CreateRunnerRequest = BaseCreateRunnerRequest &
  OneOf<{
    github: GithubConfig;
    gitlab: GitlabConfig;
  }>;

export type CreateRunnerResponse = {
  runner?: Runner;
  entityId?: string;
  action?: string;
};

export type CreateRunner = Record<string, never>;

export type GithubConfig = {
  accessToken?: string;
};

export type GitlabConfig = {
  accessToken?: string;
  baseUrl?: string;
  dockerImage?: string;
  concurrent?: number;
};

export type GetRunnerConfigRequest = {
  name?: string;
};

export type GetRunnerConfigResponse = {
  baseUrl?: string;
  dockerImage?: string;
  dockerSocketAddress?: string;
  concurrent?: number;
  pullPolicy?: RunnerPullPolicy[];
  allowedPullPolicies?: RunnerPullPolicy[];
  checkInterval?: number;
  logLevel?: RunnerLogLevel;
  shutdownTimeout?: number;
  dindName?: string;
};

export type GetRunnerConfig = Record<string, never>;

export type UpdateRunnerConfigRequest = {
  name?: string;
  baseUrl?: string;
  dockerImage?: string;
  dockerSocketAddress?: string;
  concurrent?: number;
  pullPolicy?: RunnerPullPolicies;
  allowedPullPolicies?: RunnerPullPolicies;
  checkInterval?: number;
  logLevel?: RunnerLogLevel;
  shutdownTimeout?: number;
  dindName?: string;
};

export type UpdateRunnerConfigResponse = {
  requiresReregister?: boolean;
  requiresRedeploy?: boolean;
};

export type UpdateRunnerConfig = Record<string, never>;

export type RedeployRunnerRequest = {
  name?: string;
};

export type RedeployRunnerResponse = {
  entityId?: string;
  action?: string;
};

export type RedeployRunner = Record<string, never>;

export type SetRunnerBuildkitRequest = {
  name?: string;
  isBuildkitEnabled?: boolean;
};

export type SetRunnerBuildkitResponse = {
  taskId?: string;
};

export type SetRunnerBuildkit = Record<string, never>;

export type DropRunnerRequest = {
  name?: string;
};

export type DropRunnerResponse = {
  entityId?: string;
  action?: string;
};

export type DropRunner = Record<string, never>;

export type ReregisterRunnerRequest = {
  name?: string;
};

export type ReregisterRunnerResponse = {
  entityId?: string;
  action?: string;
};

export type ReregisterRunner = Record<string, never>;

export type GetRunnerCredentialsRequest = {
  name?: string;
};

export type GetRunnerCredentialsResponse = {
  token?: string;
  target?: string;
  provider?: RunnerProvider;
};

export type GetRunnerCredentials = Record<string, never>;

export class RunnersAPI {
  static ListRunners(this:void, req: ListRunnersRequest, initReq?: fm.InitReq): Promise<ListRunnersResponse> {
    return fm.fetchRequest<ListRunnersResponse>(`/api/runners/list`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static CreateRunner(this:void, req: CreateRunnerRequest, initReq?: fm.InitReq): Promise<CreateRunnerResponse> {
    return fm.fetchRequest<CreateRunnerResponse>(`/api/runners/create`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static ValidateRunnerCredentials(this:void, req: ValidateRunnerCredentialsRequest, initReq?: fm.InitReq): Promise<ValidateRunnerCredentialsResponse> {
    return fm.fetchRequest<ValidateRunnerCredentialsResponse>(`/api/runners/validate`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static DropRunner(this:void, req: DropRunnerRequest, initReq?: fm.InitReq): Promise<DropRunnerResponse> {
    return fm.fetchRequest<DropRunnerResponse>(`/api/runners/drop`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static ReregisterRunner(this:void, req: ReregisterRunnerRequest, initReq?: fm.InitReq): Promise<ReregisterRunnerResponse> {
    return fm.fetchRequest<ReregisterRunnerResponse>(`/api/runners/reregister`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static GetRunnerCredentials(this:void, req: GetRunnerCredentialsRequest, initReq?: fm.InitReq): Promise<GetRunnerCredentialsResponse> {
    return fm.fetchRequest<GetRunnerCredentialsResponse>(`/api/runners/${req.name}/credentials?${fm.renderURLSearchParams(req, ["name"])}`, {...initReq, method: "GET"});
  }
  static GetRunnerConfig(this:void, req: GetRunnerConfigRequest, initReq?: fm.InitReq): Promise<GetRunnerConfigResponse> {
    return fm.fetchRequest<GetRunnerConfigResponse>(`/api/runners/${req.name}/config?${fm.renderURLSearchParams(req, ["name"])}`, {...initReq, method: "GET"});
  }
  static UpdateRunnerConfig(this:void, req: UpdateRunnerConfigRequest, initReq?: fm.InitReq): Promise<UpdateRunnerConfigResponse> {
    return fm.fetchRequest<UpdateRunnerConfigResponse>(`/api/runners/update_config`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static RedeployRunner(this:void, req: RedeployRunnerRequest, initReq?: fm.InitReq): Promise<RedeployRunnerResponse> {
    return fm.fetchRequest<RedeployRunnerResponse>(`/api/runners/redeploy`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static SetRunnerBuildkit(this:void, req: SetRunnerBuildkitRequest, initReq?: fm.InitReq): Promise<SetRunnerBuildkitResponse> {
    return fm.fetchRequest<SetRunnerBuildkitResponse>(`/api/runners/set_buildkit`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
}