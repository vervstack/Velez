import {WebServerAPI} from "@/app/api/velez/webserver_api.pb"
import type {
    ApplyWebServerOnboardingRequest,
    CreateWebServerRequest,
    DropWebServerRequest,
    GetWebServerRequest,
    OnboardWebServerRequest,
    ReloadWebServerRequest,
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

    onboardWebServer(req: OnboardWebServerRequest) {
        return this.mutate((initReq) => WebServerAPI.OnboardWebServer(req, initReq))
    }

    applyOnboarding(req: ApplyWebServerOnboardingRequest) {
        return this.mutate((initReq) => WebServerAPI.ApplyWebServerOnboarding(req, initReq))
    }

    dropWebServer(req: DropWebServerRequest) {
        return this.mutate((initReq) => WebServerAPI.DropWebServer(req, initReq))
    }

    reloadWebServer(req: ReloadWebServerRequest) {
        return this.mutate((initReq) => WebServerAPI.ReloadWebServer(req, initReq))
    }
}

export const webServerService = new WebServerService()
