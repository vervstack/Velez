import {WebServerAPI} from "@/app/api/velez/webserver_api.pb"
import type {
    ApplyWebServerOnboardingRequest,
    EnableAcmeCertsRequest,
    DisableAcmeCertsRequest,
    CreateWebServerRequest,
    CreateWebServerSiteRequest,
    DropWebServerRequest,
    GetOnboardPreviewRequest,
    GetWebServerConfigRequest,
    GetWebServerRequest,
    ListWebServerConfigsRequest,
    OnboardWebServerRequest,
    PutWebServerConfigRequest,
    ReloadWebServerRequest,
    SetWebServerSiteEnabledRequest,
} from "@/app/api/velez/webserver_api.pb"
import {ApiService} from "@/processes/ApiService.ts"

class WebServerService extends ApiService {
    enableAcmeCerts(req: EnableAcmeCertsRequest) {
        return this.mutate((initReq) => WebServerAPI.EnableAcmeCerts(req, initReq))
    }

    disableAcmeCerts(req: DisableAcmeCertsRequest) {
        return this.mutate((initReq) => WebServerAPI.DisableAcmeCerts(req, initReq))
    }

    listWebServers() {
        return this.execute((initReq) => WebServerAPI.ListWebServers({}, initReq))
    }

    getWebServer(req: GetWebServerRequest) {
        return this.execute((initReq) => WebServerAPI.GetWebServer(req, initReq))
    }

    createWebServer(req: CreateWebServerRequest) {
        return this.mutate((initReq) => WebServerAPI.CreateWebServer(req, initReq))
    }

    getOnboardPreview(req: GetOnboardPreviewRequest) {
        return this.execute((initReq) => WebServerAPI.GetOnboardPreview(req, initReq))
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

    listConfigs(req: ListWebServerConfigsRequest) {
        return this.execute((initReq) => WebServerAPI.ListWebServerConfigs(req, initReq))
    }

    getConfig(req: GetWebServerConfigRequest) {
        return this.execute((initReq) => WebServerAPI.GetWebServerConfig(req, initReq))
    }

    putConfig(req: PutWebServerConfigRequest) {
        return this.mutate((initReq) => WebServerAPI.PutWebServerConfig(req, initReq))
    }

    createSite(req: CreateWebServerSiteRequest) {
        return this.mutate((initReq) => WebServerAPI.CreateWebServerSite(req, initReq))
    }

    setSiteEnabled(req: SetWebServerSiteEnabledRequest) {
        return this.mutate((initReq) => WebServerAPI.SetWebServerSiteEnabled(req, initReq))
    }
}

export const webServerService = new WebServerService()
