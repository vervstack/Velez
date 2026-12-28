import {useMutation, useQuery, useQueryClient} from "@tanstack/react-query"

import type {IssueTokenRequest} from "@/app/api/velez/auth_api.pb"
import {authService} from "@/processes/api/auth.ts"

export const AUTH_TOKENS_QUERY_KEY = ["auth-tokens"]
export const AUTH_CATALOG_QUERY_KEY = ["auth-catalog"]

export function ListAuthTokensQuery() {
    return useQuery({queryKey: AUTH_TOKENS_QUERY_KEY, queryFn: () => authService.listTokens()})
}

export function AuthCatalogQuery(enabled = true) {
    return useQuery({
        queryKey: AUTH_CATALOG_QUERY_KEY,
        queryFn: () => authService.getCatalog(),
        enabled,
        staleTime: Infinity,
    })
}

export function IssueAuthTokenMutation() {
    const queryClient = useQueryClient()

    return useMutation({
        mutationFn: (req: IssueTokenRequest) => authService.issueToken(req),
        onSuccess: () => {
            queryClient.invalidateQueries({queryKey: AUTH_TOKENS_QUERY_KEY})
        },
    })
}

export function RevokeAuthTokenMutation() {
    const queryClient = useQueryClient()

    return useMutation({
        mutationFn: (id: string) => authService.revokeToken(id),
        onSuccess: () => {
            queryClient.invalidateQueries({queryKey: AUTH_TOKENS_QUERY_KEY})
        },
    })
}
