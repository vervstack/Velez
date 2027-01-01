/* eslint-disable */
// @ts-nocheck

/**
 * This file is a generated Typescript file for GRPC Gateway, DO NOT MODIFY
 */

import * as GoogleProtobufTimestamp from "./google/protobuf/timestamp.pb";

type Absent<T, K extends keyof T> = { [k in Exclude<keyof T, K>]?: undefined };

type OneOf<T> =
  | { [k in keyof T]?: undefined }
  | (keyof T extends infer K
      ? K extends string & keyof T
        ? { [k in K]: T[K] } & Absent<T, K>
        : never
      : never);

export enum BindPropagation {
  BIND_PROPAGATION_UNSPECIFIED = "BIND_PROPAGATION_UNSPECIFIED",
  BIND_PROPAGATION_PRIVATE = "BIND_PROPAGATION_PRIVATE",
  BIND_PROPAGATION_RPRIVATE = "BIND_PROPAGATION_RPRIVATE",
  BIND_PROPAGATION_SHARED = "BIND_PROPAGATION_SHARED",
  BIND_PROPAGATION_RSHARED = "BIND_PROPAGATION_RSHARED",
  BIND_PROPAGATION_SLAVE = "BIND_PROPAGATION_SLAVE",
  BIND_PROPAGATION_RSLAVE = "BIND_PROPAGATION_RSLAVE",
}

export enum ServicePattern {
  SERVICE_PATTERN_UNSPECIFIED = "SERVICE_PATTERN_UNSPECIFIED",
  SERVICE_PATTERN_POSTGRES = "SERVICE_PATTERN_POSTGRES",
  SERVICE_PATTERN_REGISTRY = "SERVICE_PATTERN_REGISTRY",
  SERVICE_PATTERN_GITHUB_RUNNER = "SERVICE_PATTERN_GITHUB_RUNNER",
  SERVICE_PATTERN_GITLAB_RUNNER = "SERVICE_PATTERN_GITLAB_RUNNER",
  SERVICE_PATTERN_COUCHDB = "SERVICE_PATTERN_COUCHDB",
  SERVICE_PATTERN_REDIS = "SERVICE_PATTERN_REDIS",
  SERVICE_PATTERN_CLICKHOUSE = "SERVICE_PATTERN_CLICKHOUSE",
  SERVICE_PATTERN_KAFKA = "SERVICE_PATTERN_KAFKA",
}

export enum ContainerFilterField {
  unspecified = "unspecified",
  service = "service",
}

export enum RestartPolicyType {
  unless_stopped = "unless_stopped",
  no = "no",
  always = "always",
  on_failure = "on_failure",
}

export enum ConfigFormat {
  yaml = "yaml",
  env = "env",
}

export enum NodeStatus {
  NodeStatus_Unknown = "NodeStatus_Unknown",
  NodeStatus_Online = "NodeStatus_Online",
  NodeStatus_Offline = "NodeStatus_Offline",
  NodeStatus_Degraded = "NodeStatus_Degraded",
}

export enum ProbeType {
  HTTP = "HTTP",
  EXEC = "EXEC",
  TCP = "TCP",
}

export enum PortProtocol {
  unknown = "unknown",
  tcp = "tcp",
  udp = "udp",
}

export enum SmerdStatus {
  unknown = "unknown",
  created = "created",
  restarting = "restarting",
  running = "running",
  removing = "removing",
  paused = "paused",
  exited = "exited",
  dead = "dead",
}

export enum ProvisioningTaskStatus {
  STATUS_UNSPECIFIED = "STATUS_UNSPECIFIED",
  PENDING = "PENDING",
  RUNNING = "RUNNING",
  DONE = "DONE",
  FAILED = "FAILED",
}

export type ProbeHttpTarget = {
  path?: string;
  expectedStatus?: number;
};

export type ProbeExecTarget = {
  command?: string;
};

export type ProbeTcpTarget = {
  port?: number;
};

type BaseProbe = {
  type?: ProbeType;
  intervalSecond?: number;
  timeoutSecond?: number;
  retries?: number;
};

export type Probe = BaseProbe &
  OneOf<{
    httpTarget: ProbeHttpTarget;
    execTarget: ProbeExecTarget;
    tcpTarget: ProbeTcpTarget;
  }>;

export type SearchImageItem = {
  name?: string;
  imageUrl?: string;
  latestTag?: string;
};

export type Port = {
  servicePortNumber?: number;
  protocol?: PortProtocol;
  exposedTo?: number;
};

export type Volume = {
  volumeName?: string;
  containerPath?: string;
  subpath?: string;
  isReadOnly?: boolean;
};

export type NetworkBind = {
  networkName?: string;
  aliases?: string[];
  ipAddress?: string;
};

export type Image = {
  name?: string;
  tags?: string[];
  labels?: Record<string, string>;
};

export type Smerd = {
  uuid?: string;
  name?: string;
  imageName?: string;
  ports?: Port[];
  volumes?: Volume[];
  status?: SmerdStatus;
  createdAt?: GoogleProtobufTimestamp.Timestamp;
  networks?: NetworkBind[];
  labels?: Record<string, string>;
  env?: Record<string, string>;
  repo?: string;
  bindMounts?: BindMount[];
  elevatedAccess?: ElevatedAccess;
};

export type Mount = {
  source?: string;
  destination?: string;
  type?: string;
  readWrite?: boolean;
};

export type DockerContainer = {
  id?: string;
  name?: string;
  imageName?: string;
  status?: SmerdStatus;
  createdAt?: GoogleProtobufTimestamp.Timestamp;
  labels?: Record<string, string>;
  env?: Record<string, string>;
  ports?: Port[];
  networks?: NetworkBind[];
  mounts?: Mount[];
  isRegistered?: boolean;
  linkedServiceName?: string;
  suggestedPattern?: ServicePattern;
  suggestedRunnerDefaults?: SuggestedRunnerDefaults;
  networkOwnerContainerId?: string;
  replacedByContainerId?: string;
  elevatedAccess?: ElevatedAccess;
  isImageWhitelisted?: boolean;
  nodeId?: string;
  nodeName?: string;
};

export type BindMount = {
  source?: string;
  target?: string;
  isReadOnly?: boolean;
  propagation?: BindPropagation;
};

export type DeviceMapping = {
  hostPath?: string;
  containerPath?: string;
  permissions?: string;
};

export type ElevatedAccess = {
  isPrivileged?: boolean;
  capAdd?: string[];
  devices?: DeviceMapping[];
  isHostPid?: boolean;
  isHostIpc?: boolean;
  isHostUserns?: boolean;
};

export type SuggestedRunnerDefaults = {
  provider?: string;
  scope?: string;
  target?: string;
  baseUrl?: string;
  labels?: string[];
  isRegistrationTokenFound?: boolean;
};

export type ContainerFilter = {
  field?: ContainerFilterField;
  value?: string;
};

export type ContainerHardware = {
  cpu?: number;
  ramMb?: number;
  memorySwapMb?: number;
};

export type ContainerSettings = {
  ports?: Port[];
  network?: NetworkBind[];
  volumes?: Volume[];
  bindMounts?: BindMount[];
  elevatedAccess?: ElevatedAccess;
};

export type ContainerHealthcheck = {
  command?: string;
  intervalSecond?: number;
  timeoutSecond?: number;
  retries?: number;
  exec?: string[];
};

export type Container = Record<string, never>;

export type RestartPolicy = {
  type?: RestartPolicyType;
  FailureCount?: number;
};

export type PlainConfigSpec = {
  configs?: Record<string, Uint8Array>;
};

export type FileConfig = {
  path?: string;
  content?: Uint8Array;
};

export type MatreshkaConfigSpec = {
  configName?: string;
  configVersion?: string;
  configFormat?: ConfigFormat;
  systemPath?: string;
};

export type Connection = {
  serviceName?: string;
  targetNetwork?: string;
  aliases?: string[];
  environment?: string;
};

export type Paging = {
  limit?: string;
  offset?: string;
};

export type NodeBaseInfo = {
  id?: string;
  name?: string;
  addr?: string;
  status?: NodeStatus;
  cpuPercent?: number;
  memPercent?: number;
  servicesCount?: string;
  region?: string;
  memUsedBytes?: string;
  memTotalBytes?: string;
};

export type ProvisioningTaskJob = {
  name?: string;
  status?: ProvisioningTaskStatus;
};

export type ProvisioningTask = {
  taskId?: string;
  entityId?: string;
  action?: string;
  status?: ProvisioningTaskStatus;
  error?: string;
  updatedAt?: GoogleProtobufTimestamp.Timestamp;
  jobs?: ProvisioningTaskJob[];
};