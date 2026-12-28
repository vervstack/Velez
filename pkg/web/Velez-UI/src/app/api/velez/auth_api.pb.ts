/* eslint-disable */
// @ts-nocheck

/**
 * This file is a generated Typescript file for GRPC Gateway, DO NOT MODIFY
 */

import * as fm from "./fetch.pb";


export enum AuthRpcKind {
  AUTH_RPC_KIND_UNSPECIFIED = "AUTH_RPC_KIND_UNSPECIFIED",
  AUTH_RPC_KIND_READ_ONLY = "AUTH_RPC_KIND_READ_ONLY",
  AUTH_RPC_KIND_READ_WRITE = "AUTH_RPC_KIND_READ_WRITE",
  AUTH_RPC_KIND_DELETE = "AUTH_RPC_KIND_DELETE",
}

export type AuthRpcMethod = {
  name?: string;
  fullMethod?: string;
  kind?: AuthRpcKind;
};

export type AuthRpcGroup = {
  name?: string;
  fullName?: string;
  methods?: AuthRpcMethod[];
};

export type AuthTokenInfo = {
  id?: string;
  name?: string;
  tokenPrefix?: string;
  allowedMethods?: string[];
  createdAt?: string;
};

export type GetAuthCatalogRequest = Record<string, never>;

export type GetAuthCatalogResponse = {
  groups?: AuthRpcGroup[];
};

export type GetAuthCatalog = Record<string, never>;

export type IssueTokenRequest = {
  name?: string;
  allowedMethods?: string[];
};

export type IssueTokenResponse = {
  token?: string;
  info?: AuthTokenInfo;
};

export type IssueToken = Record<string, never>;

export type ListTokensRequest = Record<string, never>;

export type ListTokensResponse = {
  tokens?: AuthTokenInfo[];
};

export type ListTokens = Record<string, never>;

export type RevokeTokenRequest = {
  id?: string;
};

export type RevokeTokenResponse = Record<string, never>;

export type RevokeToken = Record<string, never>;

export class AuthAPI {
  static GetAuthCatalog(this:void, req: GetAuthCatalogRequest, initReq?: fm.InitReq): Promise<GetAuthCatalogResponse> {
    return fm.fetchRequest<GetAuthCatalogResponse>(`/api/auth/catalog?${fm.renderURLSearchParams(req, [])}`, {...initReq, method: "GET"});
  }
  static IssueToken(this:void, req: IssueTokenRequest, initReq?: fm.InitReq): Promise<IssueTokenResponse> {
    return fm.fetchRequest<IssueTokenResponse>(`/api/auth/tokens/issue`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static ListTokens(this:void, req: ListTokensRequest, initReq?: fm.InitReq): Promise<ListTokensResponse> {
    return fm.fetchRequest<ListTokensResponse>(`/api/auth/tokens/list?${fm.renderURLSearchParams(req, [])}`, {...initReq, method: "GET"});
  }
  static RevokeToken(this:void, req: RevokeTokenRequest, initReq?: fm.InitReq): Promise<RevokeTokenResponse> {
    return fm.fetchRequest<RevokeTokenResponse>(`/api/auth/tokens/revoke`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
}