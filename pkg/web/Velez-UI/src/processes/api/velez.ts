import {parseGrpcError} from "@vervstack/chures";

import {
    VelezAPI,
    TasksApi,
    GetHardwareResponse,
    ListSmerdsRequest,
    ListSmerdsResponse,
    ListContainersRequest,
    ListContainersResponse,
    ContainerFilter,
    GetContainerRequest,
    DockerContainer,
    SearchImagesRequest,
    SearchImagesResponse,
    Smerd as ProtoSmerd,
    TaskStatus,
    VersionResponse,
    RegisterContainerRequest,
    RegisterContainerResponse,
    PreviewRegisterContainerRequest,
    PreviewRegisterContainerResponse,
    FinishOnboardingRequest,
    FinishOnboardingResponse,
    ListContainerImageVersionsRequest,
    ListContainerImageVersionsResponse,
    WatchContainerLogsRequest,
    WatchContainerLogsResponse,
    SelfRedeployRequest,
    SelfRedeployResponse,
} from "@/app/api/velez";
import {InitReq} from "@/app/settings/state.ts";
import {useCredentialsStore} from "@/app/settings/creds.ts";
import {CreateSmerdReq, Port, Smerd, toProto, Volume} from "@/model/smerds/Smerds.ts";
import {ApiService} from "@/processes/ApiService.ts";
import {GetInitReq} from "@/processes/api/api.ts";
import {useEnvironmentStore} from "@/app/hooks/environment/Environment.ts";

class VelezService extends ApiService {
    async ping(): Promise<VersionResponse> {
        return this.mutate((req) => VelezAPI.Version({}, req))
    }

    async getVersion(): Promise<VersionResponse> {
        return this.mutate((req) => VelezAPI.Version({}, req))
    }

    async registerContainer(body: RegisterContainerRequest): Promise<RegisterContainerResponse> {
        return this.mutate((req) => VelezAPI.RegisterContainer(body, req))
    }

    async previewRegisterContainer(body: PreviewRegisterContainerRequest): Promise<PreviewRegisterContainerResponse> {
        return this.mutate((req) => VelezAPI.PreviewRegisterContainer(body, req))
    }

    async finishOnboarding(body: FinishOnboardingRequest): Promise<FinishOnboardingResponse> {
        return this.mutate((req) => VelezAPI.FinishOnboarding(body, req))
    }

    async startContainer(id: string): Promise<void> {
        const environment = useEnvironmentStore.getState().selectedEnvironment
        await this.mutate((req) => VelezAPI.StartContainer({id, environment}, req))
    }

    async stopContainer(id: string): Promise<void> {
        const environment = useEnvironmentStore.getState().selectedEnvironment
        await this.mutate((req) => VelezAPI.StopContainer({id, environment}, req))
    }

    async restartContainer(id: string): Promise<void> {
        const environment = useEnvironmentStore.getState().selectedEnvironment
        await this.mutate((req) => VelezAPI.RestartContainer({id, environment}, req))
    }

    async dropContainer(id: string): Promise<void> {
        const environment = useEnvironmentStore.getState().selectedEnvironment
        const response = await this.mutate((req) => VelezAPI.DropSmerd({uuids: [id], environment}, req))
        if (response.failed?.length) {
            throw new Error(response.failed.map((failure) => failure.cause || "Failed to drop container").join(", "))
        }
    }

    async selfRedeploy(image: string): Promise<SelfRedeployResponse> {
        return this.mutate((req) => {
            const payload: SelfRedeployRequest = {image}
            return VelezAPI.SelfRedeploy(payload, req)
        })
    }
}

export const velezService = new VelezService()

export async function ListSmerds(req: ListSmerdsRequest, initReq: InitReq) {
    req.limit = req.limit || 10
    req.environment = req.environment || useEnvironmentStore.getState().selectedEnvironment
    return VelezAPI.ListSmerds(req, initReq)
}

export async function FetchSmerds(): Promise<ListSmerdsResponse> {
    const req: ListSmerdsRequest = {limit: 50, environment: useEnvironmentStore.getState().selectedEnvironment}
    return VelezAPI.ListSmerds(req, GetInitReq())
}

export async function FetchSmerdsByServiceId(serviceName: string): Promise<ListSmerdsResponse> {
    const req: ListSmerdsRequest = {
        name: serviceName,
        limit: 10,
        environment: useEnvironmentStore.getState().selectedEnvironment,
    }
    return VelezAPI.ListSmerds(req, GetInitReq())
}

export async function FetchSmerd(name: string): Promise<ProtoSmerd> {
    const req: ListSmerdsRequest = {name, limit: 1, environment: useEnvironmentStore.getState().selectedEnvironment}
    return VelezAPI.ListSmerds(req, GetInitReq()).then((res) => {
        if (!res.smerds || res.smerds.length === 0) {
            throw new Error("Smerd not found")
        }
        return res.smerds[0]
    })
}


export async function GetSmerd(name: string, initReq: InitReq): Promise<Smerd> {
    const req = {
        name: name,
        limit: 1,
        environment: useEnvironmentStore.getState().selectedEnvironment,
    } as ListSmerdsRequest

    return VelezAPI.ListSmerds(req, initReq).then(
        (res) => {
            if (!res.smerds || res.smerds.length === 0) {
                throw new Error("Smerd not found")
            }

            return {
                name: res.smerds[0].name,
                imageName: res.smerds[0].imageName,
                ports: (res.smerds[0].ports || [])
                    .map((v) => {
                        return {
                            servicePort: v.servicePortNumber,
                            exposedPort: v.exposedTo,
                        } as Port
                    }),
                volumes: (res.smerds[0].volumes || [])
                    .map((v) => {
                        return {
                            containerPath: v.containerPath,
                            virtualVolume: v.volumeName,
                        } as Volume
                    })
            } as Smerd
        }
    )
}


export async function FetchContainers(filters?: ContainerFilter[]): Promise<ListContainersResponse> {
    const req: ListContainersRequest = {
        environment: useEnvironmentStore.getState().selectedEnvironment,
        filters,
    }
    return VelezAPI.ListContainers(req, GetInitReq())
}

export async function FetchContainer(
    id: string,
    environment = useEnvironmentStore.getState().selectedEnvironment,
): Promise<DockerContainer> {
    const req: GetContainerRequest = {id, environment}
    return VelezAPI.GetContainer(req, GetInitReq())
}

// WatchContainerLogsStream wraps VelezAPI.WatchContainerLogs: every log line is
// forwarded to onLine as it arrives. The promise resolves when the server
// closes the stream and rejects when the stream fails; aborting the signal
// cancels the request (the rejection that follows an abort is the caller's to ignore).
export async function WatchContainerLogsStream(
    req: WatchContainerLogsRequest,
    onLine: (line: WatchContainerLogsResponse) => void,
    signal: AbortSignal
): Promise<void> {
    const initReq = useCredentialsStore.getState().getInitReq();
    const body: WatchContainerLogsRequest = {
        ...req,
        environment: req.environment || useEnvironmentStore.getState().selectedEnvironment,
    }

    try {
        return await VelezAPI.WatchContainerLogs(body, onLine, {...initReq, signal});
    } catch (e) {
        throw parseGrpcError(e);
    }
}

export async function FetchImageVersions(containerId: string): Promise<ListContainerImageVersionsResponse> {
    const req: ListContainerImageVersionsRequest = {
        containerId,
        environment: useEnvironmentStore.getState().selectedEnvironment,
    }
    return VelezAPI.ListContainerImageVersions(req, GetInitReq())
}


export async function FetchNodeHardware(initReq: InitReq): Promise<GetHardwareResponse> {
    return VelezAPI.GetHardware({}, initReq)
}


export async function ListImages(
    name: string, initReq: InitReq, registryId?: string
): Promise<SearchImagesResponse> {
    const req: SearchImagesRequest = {
        name: name,
        registryId: registryId,
    }

    return VelezAPI.SearchImages(req, initReq)
}


// DeploySmerdStream is a pilot streaming counterpart to DeploySmerd: it
// enqueues the same create_smerd task (dedup'd on the smerd's name, same as
// the unary call) and forwards live TaskStatus updates to onStatus as the
// task progresses, instead of blocking until it's done. TaskStatus doesn't
// carry the created container's details, so once the stream ends the caller
// is expected to fetch the final Smerd separately (e.g. via GetSmerd).
export async function DeploySmerdStream(
    smerd: CreateSmerdReq,
    initReq: InitReq,
    onStatus: (status: TaskStatus) => void
): Promise<void> {
    return TasksApi.CreateSmerdStream(toProto(smerd), onStatus, initReq)
}


export async function DeploySmerd(smerd: CreateSmerdReq, initReq: InitReq): Promise<Smerd> {
    return VelezAPI.CreateSmerd(toProto(smerd), initReq).then((res) => {
        return {
            name: res.name,
            imageName: res.imageName,
            ports: (res.ports || [])
                .map((v) => {
                    return {
                        servicePort: v.servicePortNumber,
                        exposedPort: v.exposedTo,
                    } as Port
                }),
            volumes: (res.volumes || [])
                .map((v) => {
                    return {
                        containerPath: v.containerPath,
                        virtualVolume: v.volumeName,
                    } as Volume
                })
        } as Smerd
    })
}
