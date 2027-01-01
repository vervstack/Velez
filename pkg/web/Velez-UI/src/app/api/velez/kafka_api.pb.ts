/* eslint-disable */
// @ts-nocheck

/**
 * This file is a generated Typescript file for GRPC Gateway, DO NOT MODIFY
 */

import * as fm from "./fetch.pb";
import * as GoogleProtobufTimestamp from "./google/protobuf/timestamp.pb";
import * as VelezApiVelezCommon from "./velez_common.pb";


export type KafkaInstance = {
  name?: string;
  port?: number;
  exposedPort?: number;
  environment?: string;
  status?: string;
  createdAt?: GoogleProtobufTimestamp.Timestamp;
  displayName?: string;
  clusterId?: string;
  group?: string;
  nodeId?: number;
  role?: string;
};

export type CreateKafkaInstanceRequest = {
  name?: string;
  environment?: string;
  box?: string;
  isPortPublished?: boolean;
  port?: number;
  ownerService?: string;
};

export type CreateKafkaInstanceResponse = {
  entityId?: string;
  action?: string;
};

export type CreateKafkaInstance = Record<string, never>;

export type ListKafkaInstancesRequest = Record<string, never>;

export type ListKafkaInstancesResponse = {
  instances?: KafkaInstance[];
  total?: number;
  provisioning?: VelezApiVelezCommon.ProvisioningTask[];
};

export type ListKafkaInstances = Record<string, never>;

export type DropKafkaInstanceRequest = {
  name?: string;
};

export type DropKafkaInstanceResponse = {
  entityId?: string;
  action?: string;
};

export type DropKafkaInstance = Record<string, never>;

export type GetKafkaInstanceCredentialsRequest = {
  name?: string;
};

export type GetKafkaInstanceCredentialsResponse = {
  internalBootstrap?: string;
  externalBootstrap?: string;
  vpnBootstrap?: string;
  securityProtocol?: string;
  clusterId?: string;
  group?: string;
  brokerBootstrapServers?: string[];
};

export type GetKafkaInstanceCredentials = Record<string, never>;

export type AddKafkaNodeRequest = {
  targetName?: string;
  name?: string;
  environment?: string;
  box?: string;
  isPortPublished?: boolean;
  port?: number;
  brokerPort?: number;
  controllerEndpoint?: string;
  sourceClusterId?: string;
  brokerReachableHost?: string;
  advertisedHost?: string;
};

export type AddKafkaNodeResponse = {
  entityId?: string;
  action?: string;
};

export type AddKafkaNode = Record<string, never>;

export type GetKafkaTopologyRequest = {
  name?: string;
};

export type GetKafkaTopologyResponse = {
  group?: string;
  clusterId?: string;
  brokers?: KafkaBrokerInfo[];
};

export type GetKafkaTopology = Record<string, never>;

export type KafkaBrokerInfo = {
  nodeId?: number;
  name?: string;
  role?: string;
  bootstrapServer?: string;
  status?: string;
};

export type KafkaTopic = {
  name?: string;
  partitions?: number;
  replicationFactor?: number;
};

export type ListKafkaTopicsRequest = {
  instanceName?: string;
};

export type ListKafkaTopicsResponse = {
  topics?: KafkaTopic[];
  total?: number;
};

export type ListKafkaTopics = Record<string, never>;

export type CreateKafkaTopicRequest = {
  instanceName?: string;
  name?: string;
  partitions?: number;
  replicationFactor?: number;
  ownerService?: string;
};

export type CreateKafkaTopicResponse = Record<string, never>;

export type CreateKafkaTopic = Record<string, never>;

export type DeleteKafkaTopicRequest = {
  instanceName?: string;
  name?: string;
};

export type DeleteKafkaTopicResponse = Record<string, never>;

export type DeleteKafkaTopic = Record<string, never>;

export class KafkaAPI {
  static CreateKafkaInstance(this:void, req: CreateKafkaInstanceRequest, initReq?: fm.InitReq): Promise<CreateKafkaInstanceResponse> {
    return fm.fetchRequest<CreateKafkaInstanceResponse>(`/api/kafka/create`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static ListKafkaInstances(this:void, req: ListKafkaInstancesRequest, initReq?: fm.InitReq): Promise<ListKafkaInstancesResponse> {
    return fm.fetchRequest<ListKafkaInstancesResponse>(`/api/kafka/list`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static DropKafkaInstance(this:void, req: DropKafkaInstanceRequest, initReq?: fm.InitReq): Promise<DropKafkaInstanceResponse> {
    return fm.fetchRequest<DropKafkaInstanceResponse>(`/api/kafka/drop`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static GetKafkaInstanceCredentials(this:void, req: GetKafkaInstanceCredentialsRequest, initReq?: fm.InitReq): Promise<GetKafkaInstanceCredentialsResponse> {
    return fm.fetchRequest<GetKafkaInstanceCredentialsResponse>(`/api/kafka/${req.name}/credentials?${fm.renderURLSearchParams(req, ["name"])}`, {...initReq, method: "GET"});
  }
  static AddKafkaNode(this:void, req: AddKafkaNodeRequest, initReq?: fm.InitReq): Promise<AddKafkaNodeResponse> {
    return fm.fetchRequest<AddKafkaNodeResponse>(`/api/kafka/nodes/add`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static GetKafkaTopology(this:void, req: GetKafkaTopologyRequest, initReq?: fm.InitReq): Promise<GetKafkaTopologyResponse> {
    return fm.fetchRequest<GetKafkaTopologyResponse>(`/api/kafka/topology`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static ListKafkaTopics(this:void, req: ListKafkaTopicsRequest, initReq?: fm.InitReq): Promise<ListKafkaTopicsResponse> {
    return fm.fetchRequest<ListKafkaTopicsResponse>(`/api/kafka/topic/list`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static CreateKafkaTopic(this:void, req: CreateKafkaTopicRequest, initReq?: fm.InitReq): Promise<CreateKafkaTopicResponse> {
    return fm.fetchRequest<CreateKafkaTopicResponse>(`/api/kafka/topic/create`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
  static DeleteKafkaTopic(this:void, req: DeleteKafkaTopicRequest, initReq?: fm.InitReq): Promise<DeleteKafkaTopicResponse> {
    return fm.fetchRequest<DeleteKafkaTopicResponse>(`/api/kafka/topic/delete`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)});
  }
}