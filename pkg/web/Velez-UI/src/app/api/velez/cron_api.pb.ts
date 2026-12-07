/* eslint-disable */
// @ts-nocheck

/**
 * This file is a generated Typescript file for GRPC Gateway, DO NOT MODIFY
 */

import * as fm from "./fetch.pb";
import * as GoogleProtobufTimestamp from "./google/protobuf/timestamp.pb";
import * as VelezApiVelezCommon from "./velez_common.pb";


export type CronJob = {
  name?: string;
  serviceName?: string;
  environment?: string;
  schedule?: string;
  image?: string;
  command?: string[];
  env?: Record<string, string>;
  volumes?: VelezApiVelezCommon.Volume[];
  onSuccess?: CronHook[];
  isDisabled?: boolean;
  lastRun?: CronRun;
};

export type CronHook = {
  exec?: CronExec;
};

export type CronExec = {
  containerName?: string;
  command?: string[];
};

export type CronRun = {
  status?: string;
  startedAt?: GoogleProtobufTimestamp.Timestamp;
  finishedAt?: GoogleProtobufTimestamp.Timestamp;
  exitCode?: number;
  error?: string;
};

export type CreateCronJobRequest = {
  cronJob?: CronJob;
};

export type CreateCronJobResponse = {
  cronJob?: CronJob;
};

export type CreateCronJob = Record<string, never>;

export type ListCronJobsRequest = {
  serviceName?: string;
  environment?: string;
};

export type ListCronJobsResponse = {
  cronJobs?: CronJob[];
};

export type ListCronJobs = Record<string, never>;

export type GetCronJobRequest = {
  serviceName?: string;
  environment?: string;
  name?: string;
};

export type GetCronJobResponse = {
  cronJob?: CronJob;
  runs?: CronRun[];
};

export type GetCronJob = Record<string, never>;

export type DeleteCronJobRequest = {
  serviceName?: string;
  environment?: string;
  name?: string;
};

export type DeleteCronJobResponse = Record<string, never>;

export type DeleteCronJob = Record<string, never>;

export type RunCronJobRequest = {
  serviceName?: string;
  environment?: string;
  name?: string;
};

export type RunCronJobResponse = Record<string, never>;

export type RunCronJob = Record<string, never>;

export class CronAPI {
  static CreateCronJob(this:void, req: CreateCronJobRequest, initReq?: fm.InitReq): Promise<CreateCronJobResponse> {
    return fm.fetchRequest<CreateCronJobResponse>(`/api/crons/create`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static ListCronJobs(this:void, req: ListCronJobsRequest, initReq?: fm.InitReq): Promise<ListCronJobsResponse> {
    return fm.fetchRequest<ListCronJobsResponse>(`/api/crons/list?${fm.renderURLSearchParams(req, [])}`, {...initReq, method: "GET"});
  }
  static GetCronJob(this:void, req: GetCronJobRequest, initReq?: fm.InitReq): Promise<GetCronJobResponse> {
    return fm.fetchRequest<GetCronJobResponse>(`/api/crons/get?${fm.renderURLSearchParams(req, [])}`, {...initReq, method: "GET"});
  }
  static DeleteCronJob(this:void, req: DeleteCronJobRequest, initReq?: fm.InitReq): Promise<DeleteCronJobResponse> {
    return fm.fetchRequest<DeleteCronJobResponse>(`/api/crons/delete`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static RunCronJob(this:void, req: RunCronJobRequest, initReq?: fm.InitReq): Promise<RunCronJobResponse> {
    return fm.fetchRequest<RunCronJobResponse>(`/api/crons/run`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
}