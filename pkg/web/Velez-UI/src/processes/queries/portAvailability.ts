import {VelezAPI} from "@/app/api/velez/velez_api.pb.ts"
import {GetInitReq} from "@/processes/api/api.ts"

export function checkPortAvailability(port: number) {
    return VelezAPI.CheckPortAvailability({port}, GetInitReq())
}
