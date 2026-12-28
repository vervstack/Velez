import {AuthAPI, AuthRpcKind} from "@/app/api/velez/auth_api.pb"
import type {AuthRpcGroup, AuthTokenInfo, IssueTokenRequest, RevokeTokenRequest} from "@/app/api/velez/auth_api.pb"
import {ApiService} from "@/processes/ApiService.ts"

class AuthService extends ApiService {
    getCatalog() {
        return this.execute((initReq) => AuthAPI.GetAuthCatalog({}, initReq))
    }

    listTokens() {
        return this.execute((initReq) => AuthAPI.ListTokens({}, initReq))
    }

    issueToken(req: IssueTokenRequest) {
        return this.mutate((initReq) => AuthAPI.IssueToken(req, initReq))
    }

    revokeToken(id: string) {
        const body: RevokeTokenRequest = {id}
        return this.mutate((initReq) => AuthAPI.RevokeToken(body, initReq))
    }
}

export const authService = new AuthService()

export {AuthRpcKind}
export type {AuthRpcGroup, AuthTokenInfo}
