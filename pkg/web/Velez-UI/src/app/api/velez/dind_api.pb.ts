/* eslint-disable */
// @ts-nocheck

/**
 * This file is a generated Typescript file for GRPC Gateway, DO NOT MODIFY
 */

import * as fm from "./fetch.pb";
import * as GoogleProtobufTimestamp from "./google/protobuf/timestamp.pb";
import * as VelezApiVelezCommon from "./velez_common.pb";


export type DindPortRange = {
  fromPort?: number;
  toPort?: number;
};

export type DindContainer = {
  id?: string;
  name?: string;
  image?: string;
  state?: string;
  status?: string;
  ports?: string;
  createdAt?: GoogleProtobufTimestamp.Timestamp;
};

export type DindInfo = {
  name?: string;
  address?: string;
  isSysboxEnabled?: boolean;
  createdAt?: GoogleProtobufTimestamp.Timestamp;
  socketExposed?: boolean;
  socketHostPort?: number;
  portRanges?: DindPortRange[];
  hasCertificate?: boolean;
  certificateExpiresAt?: GoogleProtobufTimestamp.Timestamp;
  certificateCaFingerprint?: string;
};

export type CreateDindRequest = {
  name?: string;
  environment?: string;
  isSysboxEnabled?: boolean;
  exposeSocket?: boolean;
  socketHostPort?: number;
  portRanges?: DindPortRange[];
};

export type CreateDindResponse = {
  entityId?: string;
  action?: string;
};

export type CreateDind = Record<string, never>;

export type ListDindContainersRequest = {
  name?: string;
  environment?: string;
};

export type ListDindContainersResponse = {
  containers?: DindContainer[];
};

export type ListDindContainers = Record<string, never>;

export type GetDindCertificateRequest = {
  name?: string;
  environment?: string;
};

export type GetDindCertificateResponse = {
  hasCertificate?: boolean;
  socketExposed?: boolean;
  socketHostPort?: number;
  expiresAt?: GoogleProtobufTimestamp.Timestamp;
  caFingerprint?: string;
  caPem?: string;
};

export type GetDindCertificate = Record<string, never>;

export type IssueDindCertificateRequest = {
  name?: string;
  environment?: string;
  dnsNames?: string[];
  enableSocketExposure?: boolean;
  socketHostPort?: number;
};

export type IssueDindCertificateResponse = {
  entityId?: string;
  action?: string;
};

export type IssueDindCertificate = Record<string, never>;

export type GetDindClientBundleRequest = {
  name?: string;
  environment?: string;
};

export type GetDindClientBundleResponse = {
  caPem?: string;
  certPem?: string;
  keyPem?: string;
  dockerHost?: string;
};

export type GetDindClientBundle = Record<string, never>;

export type CheckDindPortsRequest = {
  portRanges?: DindPortRange[];
  socketHostPort?: number;
  excludeDindName?: string;
  environment?: string;
};

export type CheckDindPortsResponse = {
  occupiedPorts?: number[];
  reason?: string;
};

export type CheckDindPorts = Record<string, never>;

export type UpdateDindPortsRequest = {
  name?: string;
  environment?: string;
  portRanges?: DindPortRange[];
};

export type UpdateDindPortsResponse = {
  entityId?: string;
  action?: string;
};

export type UpdateDindPorts = Record<string, never>;

export type SetDindSocketExposureRequest = {
  name?: string;
  environment?: string;
  exposeSocket?: boolean;
  socketHostPort?: number;
};

export type SetDindSocketExposureResponse = {
  entityId?: string;
  action?: string;
};

export type SetDindSocketExposure = Record<string, never>;

export type ListDindsRequest = Record<string, never>;

export type ListDindsResponse = {
  dinds?: DindInfo[];
  provisioning?: VelezApiVelezCommon.ProvisioningTask[];
};

export type ListDinds = Record<string, never>;

export type DropDindRequest = {
  name?: string;
};

export type DropDindResponse = {
  entityId?: string;
  action?: string;
};

export type DropDind = Record<string, never>;

export class DindAPI {
  static CreateDind(this:void, req: CreateDindRequest, initReq?: fm.InitReq): Promise<CreateDindResponse> {
    return fm.fetchRequest<CreateDindResponse>(`/api/dind/create`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static ListDinds(this:void, req: ListDindsRequest, initReq?: fm.InitReq): Promise<ListDindsResponse> {
    return fm.fetchRequest<ListDindsResponse>(`/api/dind/list`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static DropDind(this:void, req: DropDindRequest, initReq?: fm.InitReq): Promise<DropDindResponse> {
    return fm.fetchRequest<DropDindResponse>(`/api/dind/drop`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static ListDindContainers(this:void, req: ListDindContainersRequest, initReq?: fm.InitReq): Promise<ListDindContainersResponse> {
    return fm.fetchRequest<ListDindContainersResponse>(`/api/dind/containers`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static GetDindCertificate(this:void, req: GetDindCertificateRequest, initReq?: fm.InitReq): Promise<GetDindCertificateResponse> {
    return fm.fetchRequest<GetDindCertificateResponse>(`/api/dind/certificate/get`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static IssueDindCertificate(this:void, req: IssueDindCertificateRequest, initReq?: fm.InitReq): Promise<IssueDindCertificateResponse> {
    return fm.fetchRequest<IssueDindCertificateResponse>(`/api/dind/certificate/issue`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static GetDindClientBundle(this:void, req: GetDindClientBundleRequest, initReq?: fm.InitReq): Promise<GetDindClientBundleResponse> {
    return fm.fetchRequest<GetDindClientBundleResponse>(`/api/dind/certificate/bundle`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static CheckDindPorts(this:void, req: CheckDindPortsRequest, initReq?: fm.InitReq): Promise<CheckDindPortsResponse> {
    return fm.fetchRequest<CheckDindPortsResponse>(`/api/dind/ports/check`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static UpdateDindPorts(this:void, req: UpdateDindPortsRequest, initReq?: fm.InitReq): Promise<UpdateDindPortsResponse> {
    return fm.fetchRequest<UpdateDindPortsResponse>(`/api/dind/ports/update`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static SetDindSocketExposure(this:void, req: SetDindSocketExposureRequest, initReq?: fm.InitReq): Promise<SetDindSocketExposureResponse> {
    return fm.fetchRequest<SetDindSocketExposureResponse>(`/api/dind/socket`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
}