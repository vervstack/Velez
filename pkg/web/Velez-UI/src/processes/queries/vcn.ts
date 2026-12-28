import {useIsMutating, useMutation, useQuery, useQueryClient} from "@tanstack/react-query"

import type {
    ConnectServiceRequest,
    CreateVcnNetworkRequest,
    CreateVcnPreauthKeyRequest,
} from "@/app/api/velez/verv_closed_network.pb"
import {vcnService} from "@/processes/api/vcn.ts"

const VCN_NETWORKS_QUERY_KEY = ["vcn", "networks"]
const VCN_NETWORK_DETAILS_QUERY_KEY = ["vcn", "network"]

function vcnNetworkQueryKey(networkId: string) {
    return [...VCN_NETWORK_DETAILS_QUERY_KEY, networkId]
}

function vcnNetworkUsersQueryKey(networkId: string) {
    return ["vcn", "network-users", networkId]
}

function vcnRoutesQueryKey(networkId: string) {
    return ["vcn", "routes", networkId]
}

function vcnPreauthKeysQueryKey(networkId: string, namespaceId: string) {
    return ["vcn", "preauth-keys", networkId, namespaceId]
}

export function useListVcnNetworksQuery(enabled = true) {
    return useQuery({
        queryKey: VCN_NETWORKS_QUERY_KEY,
        queryFn: () => vcnService.listNetworks().then((response) => response.networks ?? []),
        enabled,
    })
}

export function useVcnNetworkQuery(networkId: string) {
    return useQuery({
        queryKey: vcnNetworkQueryKey(networkId),
        queryFn: () => vcnService.getNetwork(networkId),
        enabled: Boolean(networkId),
    })
}

export function useVcnNetworkUsersQuery(networkId: string) {
    return useQuery({
        queryKey: vcnNetworkUsersQueryKey(networkId),
        queryFn: () => vcnService.listNetworkUsers(networkId).then((response) => {
            const details = response.detailedUsers ?? []
            return (response.users ?? []).map(user => ({
                ...user,
                nodes: details.find(detail => detail.user?.id === user.id)?.nodes ?? [],
            }))
        }),
    })
}

export function useCreateVcnNetworkUserMutation(networkId: string) {
    const queryClient = useQueryClient()
    return useMutation({
        mutationFn: (name: string) => vcnService.createNetworkUser(networkId, name),
        onSuccess: () => queryClient.invalidateQueries({queryKey: vcnNetworkUsersQueryKey(networkId)}),
    })
}

export function useDeleteVcnNetworkUserMutation(networkId: string) {
    const queryClient = useQueryClient()
    return useMutation({
        mutationFn: (userId: string) => vcnService.deleteNetworkUser(networkId, userId),
        onSuccess: () => {
            void queryClient.invalidateQueries({queryKey: vcnRoutesQueryKey(networkId)})
            void queryClient.invalidateQueries({queryKey: vcnNetworkQueryKey(networkId)})
            return queryClient.invalidateQueries({queryKey: vcnNetworkUsersQueryKey(networkId)})
        },
    })
}

export function useVcnRoutesQuery(networkId: string) {
    return useQuery({
        queryKey: vcnRoutesQueryKey(networkId),
        queryFn: () => vcnService.listRoutes(networkId).then((response) => response.routes ?? []),
    })
}

export function useSetVcnRouteEnabledMutation(networkId: string) {
    const queryClient = useQueryClient()
    return useMutation({
        mutationFn: ({routeId, isEnabled}: {routeId: string, isEnabled: boolean}) =>
            vcnService.setRouteEnabled(networkId, routeId, isEnabled),
        onSuccess: () => queryClient.invalidateQueries({queryKey: vcnRoutesQueryKey(networkId)}),
    })
}

export function useDeleteVcnRouteMutation(networkId: string) {
    const queryClient = useQueryClient()
    return useMutation({
        mutationFn: (routeId: string) => vcnService.deleteRoute(networkId, routeId),
        onSuccess: () => queryClient.invalidateQueries({queryKey: vcnRoutesQueryKey(networkId)}),
    })
}

export function useVcnPreauthKeysQuery(networkId: string, namespaceId: string) {
    return useQuery({
        queryKey: vcnPreauthKeysQueryKey(networkId, namespaceId),
        queryFn: () => vcnService.listPreauthKeys(networkId, namespaceId).then((response) => response.keys ?? []),
    })
}

export function useReloadVcnPreauthKeys(networkId: string, namespaceId: string) {
    const queryClient = useQueryClient()

    return function reloadPreauthKeys() {
        return queryClient.refetchQueries({queryKey: vcnPreauthKeysQueryKey(networkId, namespaceId), exact: true})
    }
}

export function useCreateVcnPreauthKeyMutation(networkId: string, namespaceId: string) {
    const queryClient = useQueryClient()
    return useMutation({
        mutationFn: (options: Pick<CreateVcnPreauthKeyRequest, "reusable" | "ephemeral" | "expirationSeconds">) =>
            vcnService.createPreauthKey({...options, networkId, namespaceId}).then(({key}) => {
                if (!key?.key) throw new Error("Headscale did not return a preauth key.")
                return key
            }),
        gcTime: 0,
        onSuccess: () => {
            void queryClient.invalidateQueries({queryKey: vcnPreauthKeysQueryKey(networkId, namespaceId)})
        },
    })
}

export function useExpireVcnPreauthKeyMutation(networkId: string, namespaceId: string) {
    const queryClient = useQueryClient()
    return useMutation({
        mutationFn: (key: string) => vcnService.expirePreauthKey(networkId, namespaceId, key),
        gcTime: 0,
        onSuccess: () => queryClient.invalidateQueries({queryKey: vcnPreauthKeysQueryKey(networkId, namespaceId)}),
    })
}

export function useRemoveVcnPeerMutation(networkId: string) {
    const queryClient = useQueryClient()
    return useMutation({
        mutationFn: (peerId: string) => vcnService.removePeer(networkId, peerId),
        onSuccess: () => {
            void queryClient.invalidateQueries({queryKey: vcnRoutesQueryKey(networkId)})
            void queryClient.invalidateQueries({queryKey: vcnNetworkUsersQueryKey(networkId)})
            return queryClient.invalidateQueries({queryKey: vcnNetworkQueryKey(networkId)})
        },
    })
}

export function useCreateVcnNetworkMutation() {
    const queryClient = useQueryClient()

    return useMutation({
        mutationFn: (req: CreateVcnNetworkRequest) => vcnService.createNetwork(req),
        gcTime: 0,
        onSuccess: () => {
            void queryClient.invalidateQueries({queryKey: VCN_NETWORKS_QUERY_KEY})
            void queryClient.invalidateQueries({queryKey: ["services"]})
        },
    })
}

export function useDropVcnNetworkMutation() {
    const queryClient = useQueryClient()

    return useMutation({
        mutationFn: (id: string) => vcnService.dropNetwork(id),
        onSuccess: () => {
            void queryClient.invalidateQueries({queryKey: ["services"]})
            return queryClient.invalidateQueries({queryKey: VCN_NETWORKS_QUERY_KEY})
        },
    })
}

export function useIssueNetworkApiKeyMutation(networkId: string) {
    const queryClient = useQueryClient()

    return useMutation({
        mutationFn: () => vcnService.issueApiKey(networkId).then((response) => {
            if (!response.key) throw new Error("Headscale did not return an API key.")
            return response
        }),
        gcTime: 0,
        onSuccess: () => {
            void queryClient.invalidateQueries({queryKey: vcnNetworkQueryKey(networkId)})
        },
    })
}

export function useExpireNetworkApiKeyMutation(networkId: string) {
    const queryClient = useQueryClient()

    return useMutation({
        mutationFn: (prefix: string) => vcnService.expireApiKey(networkId, prefix),
        onSuccess: () => queryClient.invalidateQueries({queryKey: vcnNetworkQueryKey(networkId)}),
    })
}

function connectServiceFilter(serviceName: string) {
    return {mutationKey: ["vcn", "connect-service", serviceName], exact: true}
}

export function useConnectServiceMutation(serviceName: string) {
    const queryClient = useQueryClient()
    const filters = connectServiceFilter(serviceName)
    const isPending = useIsMutating(filters) > 0
    const mutation = useMutation({
        mutationKey: filters.mutationKey,
        mutationFn: (req: ConnectServiceRequest) => vcnService.connectService(req),
        gcTime: 1_000,
        onSuccess: (_, req) => {
            if (req.networkId) {
                void queryClient.invalidateQueries({queryKey: vcnNetworkQueryKey(req.networkId)})
            }
        },
    })

    function connectService(req: ConnectServiceRequest) {
        if (queryClient.isMutating(filters)) return

        return mutation.mutateAsync(req).finally(mutation.reset)
    }

    return {connectService, isPending}
}

export function useIsConnectServicePending(serviceName: string) {
    return useIsMutating(connectServiceFilter(serviceName)) > 0
}
