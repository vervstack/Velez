import {ServiceApi, CreateServiceRequest} from "@/app/api/velez";

import {InitReq} from "@/app/settings/state.ts";

export async function CreateService(initReq: InitReq, req: CreateServiceRequest): Promise<void> {
    req.environment = ""
    ServiceApi.CreateService(req, initReq);
    return
}
