import {VelezAPI} from "@/app/api/velez/velez_api.pb.ts"

export function checkPortAvailability(port: number) {
    return VelezAPI.CheckPortAvailability({port})
}
