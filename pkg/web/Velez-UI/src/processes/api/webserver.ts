import {WebServerAPI} from "@/app/api/velez/webserver_api.pb"
import type {
    CreateWebServerRequest,
    DropWebServerRequest,
    GetWebServerRequest,
} from "@/app/api/velez/webserver_api.pb"
import {ApiService} from "@/processes/ApiService.ts"

class WebServerService extends ApiService {
    listWebServers() {
        return this.execute((initReq) => WebServerAPI.ListWebServers({}, initReq))
    }

    getWebServer(req: GetWebServerRequest) {
        return this.execute((initReq) => WebServerAPI.GetWebServer(req, initReq))
    }

    createWebServer(req: CreateWebServerRequest) {
        return this.mutate((initReq) => WebServerAPI.CreateWebServer(req, initReq))
    }

    dropWebServer(req: DropWebServerRequest) {
        return this.mutate((initReq) => WebServerAPI.DropWebServer(req, initReq))
    }
}

export const webServerService = new WebServerService()
