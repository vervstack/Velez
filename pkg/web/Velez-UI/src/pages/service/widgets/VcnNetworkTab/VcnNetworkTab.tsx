import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx";
import CollapsibleListSection from "@/components/CollapsibleListSection/CollapsibleListSection.tsx";
import SkeletonLoader from "@/components/base/SkeletonLoader.tsx";
import VcnUsers from "@/pages/vcn/components/VcnUsers/VcnUsers.tsx";
import VcnRoutes from "@/pages/vcn/components/VcnRoutes/VcnRoutes.tsx";
import VcnPreauthKeys from "@/pages/vcn/components/VcnPreauthKeys/VcnPreauthKeys.tsx";
import VcnPeers from "@/pages/vcn/components/VcnPeers/VcnPeers.tsx";
import VcnApiKeys from "@/pages/vcn/components/VcnApiKeys/VcnApiKeys.tsx";
import {
    useVcnNetworkQuery,
    useVcnNetworkUsersQuery,
    useVcnPreauthKeysQuery,
    useVcnRoutesQuery,
} from "@/processes/queries/vcn.ts";
import cls from "@/pages/service/widgets/VcnNetworkTab/VcnNetworkTab.module.css";

interface Props {
    networkId: string;
    tab: 'users' | 'peers' | 'api-keys' | 'routes' | 'preauth-keys';
}

export default function VcnNetworkTab({networkId, tab}: Props) {
    const query = useVcnNetworkQuery(networkId);
    const users = useVcnNetworkUsersQuery(networkId);
    const routes = useVcnRoutesQuery(networkId);
    const firstUserId = users.data?.find(user => user.id)?.id ?? "";
    const preauthKeys = useVcnPreauthKeysQuery(networkId, firstUserId);

    if (query.isLoading) return <SkeletonLoader shape="block" height="12rem"/>;
    if (query.isError || !query.data) {
        return <QueryErrorState
            message={query.error?.message ?? "Failed to load network details."}
            onRetry={query.refetch}
        />;
    }

    if (tab === 'users') {
        return <CollapsibleListSection
            title="Users"
            items={users.data ?? []}
            searchableText={user => `${user.id ?? ""} ${user.name ?? ""}`}
            renderItem={user => <div className={cls.Item} key={user.id}>{user.name || user.id}</div>}
            renderList={items => <>{items}<VcnUsers networkId={networkId}/></>}
        />;
    }

    if (tab === 'routes') {
        return <CollapsibleListSection
            title="Routes"
            items={routes.data ?? []}
            searchableText={route => `${route.prefix ?? ""} ${route.nodeName ?? ""} ${route.id ?? ""}`}
            renderItem={route => <div className={cls.Item} key={route.id}>{route.prefix || route.nodeName || route.id}</div>}
            renderList={items => <>{items}<VcnRoutes networkId={networkId}/></>}
        />;
    }

    if (tab === 'preauth-keys') {
        return <CollapsibleListSection
            title="Preauth keys"
            items={preauthKeys.data ?? []}
            searchableText={key => `${key.id ?? ""} ${key.namespaceName ?? ""} ${key.reusable ? "reusable" : ""} ${key.used ? "used" : ""}`}
            renderItem={key => <div className={cls.Item} key={key.id}>{key.id || key.namespaceName}</div>}
            renderList={items => <>{items}<VcnPreauthKeys networkId={networkId}/></>}
        />;
    }

    if (tab === 'peers') {
        return <CollapsibleListSection
            title="Peers"
            items={query.data.peers ?? []}
            searchableText={peer => `${peer.host ?? ""} ${peer.id ?? ""} ${peer.status ?? ""} ${peer.ipAddresses?.join(" ") ?? ""}`}
            renderItem={() => null}
            renderList={() => <VcnPeers
                networkId={networkId}
                peers={query.data.peers}
                loadError={query.error}
                onReload={query.refetch}
            />}
        />;
    }

    return <CollapsibleListSection
        title="API keys"
        items={query.data.apiKeys ?? []}
        searchableText={key => `${key.prefix ?? ""} ${key.createdAt ?? ""}`}
        renderItem={() => null}
        renderList={() => <VcnApiKeys
            networkId={networkId}
            apiKeys={query.data.apiKeys}
            loadError={query.error}
            onReload={query.refetch}
        />}
    />;
}
