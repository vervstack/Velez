/* eslint-disable */
// @ts-nocheck

/**
 * This file is a generated Typescript file for GRPC Gateway, DO NOT MODIFY
 */

import * as fm from "./fetch.pb";


export enum SelfUpgradeTrack {
  SELF_UPGRADE_TRACK_PATCH = "SELF_UPGRADE_TRACK_PATCH",
  SELF_UPGRADE_TRACK_MINOR = "SELF_UPGRADE_TRACK_MINOR",
  SELF_UPGRADE_TRACK_RC = "SELF_UPGRADE_TRACK_RC",
}

export type Settings = {
  isSysboxEnabled?: boolean;
  isSysboxWhitelistIgnored?: boolean;
  isAutoUpdateEnabled?: boolean;
  autoUpdateCheckPeriodSeconds?: string;
  isSelfUpgradeEnabled?: boolean;
  selfUpgradeTrack?: SelfUpgradeTrack;
};

export type GetSettingsRequest = Record<string, never>;

export type GetSettingsResponse = {
  settings?: Settings;
};

export type GetSettings = Record<string, never>;

export type UpdateSettingsRequest = {
  isSysboxEnabled?: boolean;
  isSysboxWhitelistIgnored?: boolean;
  isAutoUpdateEnabled?: boolean;
  autoUpdateCheckPeriodSeconds?: string;
  isSelfUpgradeEnabled?: boolean;
  selfUpgradeTrack?: SelfUpgradeTrack;
};

export type UpdateSettingsResponse = {
  settings?: Settings;
};

export type UpdateSettings = Record<string, never>;

export type GetSysboxStatusRequest = Record<string, never>;

export type GetSysboxStatusResponse = {
  osType?: string;
  kernelVersion?: string;
  dockerVersion?: string;
  isRootless?: boolean;
  isSnap?: boolean;
  isRuntimeRegistered?: boolean;
  containersTotal?: number;
  containersOnSysbox?: number;
};

export type GetSysboxStatus = Record<string, never>;

export type RunSysboxSmokeTestRequest = Record<string, never>;

export type RunSysboxSmokeTestResponse = {
  isPassed?: boolean;
  failure?: string;
};

export type RunSysboxSmokeTest = Record<string, never>;

export type RebuildAddressesRequest = Record<string, never>;

export type RebuildAddressesResponse = Record<string, never>;

export type RebuildAddresses = Record<string, never>;

export type GetAddressesRebuildStatusRequest = Record<string, never>;

export type GetAddressesRebuildStatusResponse = {
  isRunning?: boolean;
  totalSteps?: number;
  doneSteps?: number;
  lastError?: string;
};

export type GetAddressesRebuildStatus = Record<string, never>;

export type WhitelistedImage = {
  id?: string;
  repository?: string;
  isBuiltin?: boolean;
};

export type ListWhitelistedImagesRequest = Record<string, never>;

export type ListWhitelistedImagesResponse = {
  images?: WhitelistedImage[];
};

export type ListWhitelistedImages = Record<string, never>;

export type RemoveWhitelistedImageRequest = {
  id?: string;
};

export type RemoveWhitelistedImageResponse = Record<string, never>;

export type RemoveWhitelistedImage = Record<string, never>;

export type Box = {
  name?: string;
  cpu?: number;
  ramMb?: string;
  diskMb?: string;
  isBuiltin?: boolean;
};

export type ListResourceBoxesRequest = Record<string, never>;

export type ListResourceBoxesResponse = {
  boxes?: Box[];
};

export type ListResourceBoxes = Record<string, never>;

export class SettingsAPI {
  static GetSettings(this:void, req: GetSettingsRequest, initReq?: fm.InitReq): Promise<GetSettingsResponse> {
    return fm.fetchRequest<GetSettingsResponse>(`/api/settings/get?${fm.renderURLSearchParams(req, [])}`, {...initReq, method: "GET"});
  }
  static UpdateSettings(this:void, req: UpdateSettingsRequest, initReq?: fm.InitReq): Promise<UpdateSettingsResponse> {
    return fm.fetchRequest<UpdateSettingsResponse>(`/api/settings/update`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static RebuildAddresses(this:void, req: RebuildAddressesRequest, initReq?: fm.InitReq): Promise<RebuildAddressesResponse> {
    return fm.fetchRequest<RebuildAddressesResponse>(`/api/settings/addresses/rebuild`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static GetAddressesRebuildStatus(this:void, req: GetAddressesRebuildStatusRequest, initReq?: fm.InitReq): Promise<GetAddressesRebuildStatusResponse> {
    return fm.fetchRequest<GetAddressesRebuildStatusResponse>(`/api/settings/addresses/rebuild/status?${fm.renderURLSearchParams(req, [])}`, {...initReq, method: "GET"});
  }
  static GetSysboxStatus(this:void, req: GetSysboxStatusRequest, initReq?: fm.InitReq): Promise<GetSysboxStatusResponse> {
    return fm.fetchRequest<GetSysboxStatusResponse>(`/api/settings/sysbox_status?${fm.renderURLSearchParams(req, [])}`, {...initReq, method: "GET"});
  }
  static ListResourceBoxes(this:void, req: ListResourceBoxesRequest, initReq?: fm.InitReq): Promise<ListResourceBoxesResponse> {
    return fm.fetchRequest<ListResourceBoxesResponse>(`/api/settings/resource_boxes?${fm.renderURLSearchParams(req, [])}`, {...initReq, method: "GET"});
  }
  static RunSysboxSmokeTest(this:void, req: RunSysboxSmokeTestRequest, initReq?: fm.InitReq): Promise<RunSysboxSmokeTestResponse> {
    return fm.fetchRequest<RunSysboxSmokeTestResponse>(`/api/settings/sysbox_smoke_test`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static ListWhitelistedImages(this:void, req: ListWhitelistedImagesRequest, initReq?: fm.InitReq): Promise<ListWhitelistedImagesResponse> {
    return fm.fetchRequest<ListWhitelistedImagesResponse>(`/api/settings/whitelisted_images?${fm.renderURLSearchParams(req, [])}`, {...initReq, method: "GET"});
  }
  static RemoveWhitelistedImage(this:void, req: RemoveWhitelistedImageRequest, initReq?: fm.InitReq): Promise<RemoveWhitelistedImageResponse> {
    return fm.fetchRequest<RemoveWhitelistedImageResponse>(`/api/settings/whitelisted_images/remove`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
}