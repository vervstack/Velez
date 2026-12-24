/* eslint-disable */
// @ts-nocheck

/**
 * This file is a generated Typescript file for GRPC Gateway, DO NOT MODIFY
 */

import * as fm from "./fetch.pb";
import * as GoogleProtobufTimestamp from "./google/protobuf/timestamp.pb";


export type DmsInstance = {
  name?: string;
  engineType?: string;
  serviceKey?: string;
  environment?: string;
  createdAt?: GoogleProtobufTimestamp.Timestamp;
};

export type DmsTokenMeta = {
  id?: string;
  maskedPreview?: string;
  label?: string;
  createdAt?: GoogleProtobufTimestamp.Timestamp;
};

export type DmsZone = {
  id?: string;
  name?: string;
  account?: string;
  tokenId?: string;
};

export type DnsRecord = {
  id?: string;
  zoneId?: string;
  type?: string;
  name?: string;
  content?: string;
  ttl?: number;
  proxied?: boolean;
};

export type CreateDmsInstanceRequest = {
  name?: string;
  engineType?: string;
  environment?: string;
};

export type CreateDmsInstanceResponse = {
  taskId?: string;
  action?: string;
  entityId?: string;
};

export type CreateDmsInstance = Record<string, never>;

export type ListDmsInstancesRequest = Record<string, never>;

export type ListDmsInstancesResponse = {
  instances?: DmsInstance[];
};

export type ListDmsInstances = Record<string, never>;

export type GetDmsInstanceRequest = {
  name?: string;
};

export type GetDmsInstanceResponse = {
  instance?: DmsInstance;
};

export type GetDmsInstance = Record<string, never>;

export type DropDmsInstanceRequest = {
  name?: string;
};

export type DropDmsInstanceResponse = {
  taskId?: string;
  action?: string;
  entityId?: string;
};

export type DropDmsInstance = Record<string, never>;

export type AddDmsTokenRequest = {
  instanceName?: string;
  engineType?: string;
  token?: string;
  label?: string;
};

export type AddDmsTokenResponse = {
  token?: DmsTokenMeta;
  zones?: DmsZone[];
};

export type AddDmsToken = Record<string, never>;

export type PingDmsTokenRequest = {
  engineType?: string;
  token?: string;
};

export type PingDmsTokenResponse = {
  zones?: DmsZone[];
};

export type PingDmsToken = Record<string, never>;

export type ListDmsTokensRequest = {
  instanceName?: string;
};

export type ListDmsTokensResponse = {
  tokens?: DmsTokenMeta[];
};

export type ListDmsTokens = Record<string, never>;

export type DeleteDmsTokenRequest = {
  instanceName?: string;
  tokenId?: string;
};

export type DeleteDmsTokenResponse = Record<string, never>;

export type DeleteDmsToken = Record<string, never>;

export type GetDmsTokenCredentialsRequest = {
  instanceName?: string;
  tokenId?: string;
};

export type GetDmsTokenCredentialsResponse = {
  token?: string;
};

export type GetDmsTokenCredentials = Record<string, never>;

export type ListDmsZonesRequest = {
  instanceName?: string;
};

export type ListDmsZonesResponse = {
  zones?: DmsZone[];
};

export type ListDmsZones = Record<string, never>;

export type ListDmsRecordsRequest = {
  instanceName?: string;
  zoneId?: string;
};

export type ListDmsRecordsResponse = {
  records?: DnsRecord[];
};

export type ListDmsRecords = Record<string, never>;

export type CreateDmsRecordRequest = {
  instanceName?: string;
  zoneId?: string;
  type?: string;
  name?: string;
  content?: string;
  ttl?: number;
  proxied?: boolean;
};

export type CreateDmsRecordResponse = {
  record?: DnsRecord;
};

export type CreateDmsRecord = Record<string, never>;

export type UpdateDmsRecordRequest = {
  instanceName?: string;
  zoneId?: string;
  recordId?: string;
  type?: string;
  name?: string;
  content?: string;
  ttl?: number;
  proxied?: boolean;
};

export type UpdateDmsRecordResponse = {
  record?: DnsRecord;
};

export type UpdateDmsRecord = Record<string, never>;

export type DeleteDmsRecordRequest = {
  instanceName?: string;
  zoneId?: string;
  recordId?: string;
};

export type DeleteDmsRecordResponse = Record<string, never>;

export type DeleteDmsRecord = Record<string, never>;

export type AssignDmsDomainRequest = {
  instanceName?: string;
  zoneId?: string;
  name?: string;
  targetIp?: string;
  proxied?: boolean;
};

export type AssignDmsDomainResponse = {
  record?: DnsRecord;
};

export type AssignDmsDomain = Record<string, never>;

export class DmsAPI {
  static CreateDmsInstance(this:void, req: CreateDmsInstanceRequest, initReq?: fm.InitReq): Promise<CreateDmsInstanceResponse> {
    return fm.fetchRequest<CreateDmsInstanceResponse>(`/api/dms/create`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static ListDmsInstances(this:void, req: ListDmsInstancesRequest, initReq?: fm.InitReq): Promise<ListDmsInstancesResponse> {
    return fm.fetchRequest<ListDmsInstancesResponse>(`/api/dms/list`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static GetDmsInstance(this:void, req: GetDmsInstanceRequest, initReq?: fm.InitReq): Promise<GetDmsInstanceResponse> {
    return fm.fetchRequest<GetDmsInstanceResponse>(`/api/dms/${req.name}?${fm.renderURLSearchParams(req, ["name"])}`, {...initReq, method: "GET"});
  }
  static DropDmsInstance(this:void, req: DropDmsInstanceRequest, initReq?: fm.InitReq): Promise<DropDmsInstanceResponse> {
    return fm.fetchRequest<DropDmsInstanceResponse>(`/api/dms/drop`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static AddDmsToken(this:void, req: AddDmsTokenRequest, initReq?: fm.InitReq): Promise<AddDmsTokenResponse> {
    return fm.fetchRequest<AddDmsTokenResponse>(`/api/dms/token/add`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static PingDmsToken(this:void, req: PingDmsTokenRequest, initReq?: fm.InitReq): Promise<PingDmsTokenResponse> {
    return fm.fetchRequest<PingDmsTokenResponse>(`/api/dms/token/ping`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static ListDmsTokens(this:void, req: ListDmsTokensRequest, initReq?: fm.InitReq): Promise<ListDmsTokensResponse> {
    return fm.fetchRequest<ListDmsTokensResponse>(`/api/dms/token/list`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static DeleteDmsToken(this:void, req: DeleteDmsTokenRequest, initReq?: fm.InitReq): Promise<DeleteDmsTokenResponse> {
    return fm.fetchRequest<DeleteDmsTokenResponse>(`/api/dms/token/delete`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static GetDmsTokenCredentials(this:void, req: GetDmsTokenCredentialsRequest, initReq?: fm.InitReq): Promise<GetDmsTokenCredentialsResponse> {
    return fm.fetchRequest<GetDmsTokenCredentialsResponse>(`/api/dms/${req.instanceName}/token/${req.tokenId}/credentials?${fm.renderURLSearchParams(req, ["instanceName", "tokenId"])}`, {...initReq, method: "GET"});
  }
  static ListDmsZones(this:void, req: ListDmsZonesRequest, initReq?: fm.InitReq): Promise<ListDmsZonesResponse> {
    return fm.fetchRequest<ListDmsZonesResponse>(`/api/dms/zone/list`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static ListDmsRecords(this:void, req: ListDmsRecordsRequest, initReq?: fm.InitReq): Promise<ListDmsRecordsResponse> {
    return fm.fetchRequest<ListDmsRecordsResponse>(`/api/dms/record/list`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static CreateDmsRecord(this:void, req: CreateDmsRecordRequest, initReq?: fm.InitReq): Promise<CreateDmsRecordResponse> {
    return fm.fetchRequest<CreateDmsRecordResponse>(`/api/dms/record/create`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static UpdateDmsRecord(this:void, req: UpdateDmsRecordRequest, initReq?: fm.InitReq): Promise<UpdateDmsRecordResponse> {
    return fm.fetchRequest<UpdateDmsRecordResponse>(`/api/dms/record/update`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static DeleteDmsRecord(this:void, req: DeleteDmsRecordRequest, initReq?: fm.InitReq): Promise<DeleteDmsRecordResponse> {
    return fm.fetchRequest<DeleteDmsRecordResponse>(`/api/dms/record/delete`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static AssignDmsDomain(this:void, req: AssignDmsDomainRequest, initReq?: fm.InitReq): Promise<AssignDmsDomainResponse> {
    return fm.fetchRequest<AssignDmsDomainResponse>(`/api/dms/domain/assign`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
}