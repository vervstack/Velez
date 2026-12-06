import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx";
import SkeletonLoader from "@/components/base/SkeletonLoader.tsx";
import VcnUsers from "@/pages/vcn/components/VcnUsers/VcnUsers.tsx";
import VcnRoutes from "@/pages/vcn/components/VcnRoutes/VcnRoutes.tsx";
import VcnPreauthKeys from "@/pages/vcn/components/VcnPreauthKeys/VcnPreauthKeys.tsx";
import VcnPeers from "@/pages/vcn/components/VcnPeers/VcnPeers.tsx";
import VcnApiKeys from "@/pages/vcn/components/VcnApiKeys/VcnApiKeys.tsx";
import {useVcnNetworkQuery} from "@/processes/queries/vcn.ts";

interface Props {
    networkId: string;
    tab: 'users' | 'peers' | 'api-keys' | 'routes' | 'preauth-keys';
}

export default function VcnNetworkTab({networkId, tab}: Props) {
    const query = useVcnNetworkQuery(networkId);
    if (query.isLoading) return <SkeletonLoader shape="block" height="12rem"/>;
    if (query.isError || !query.data) {
        return <QueryErrorState
            message={query.error?.message ?? "Failed to load network details."}
            onRetry={query.refetch}
        />;
    }
    if (tab === 'users') return <VcnUsers networkId={networkId}/>;
    if (tab === 'routes') return <VcnRoutes networkId={networkId}/>;
    if (tab === 'preauth-keys') return <VcnPreauthKeys networkId={networkId}/>;
    if (tab === 'peers') return <VcnPeers networkId={networkId} peers={query.data.peers} loadError={query.error} onReload={query.refetch}/>;
    return <VcnApiKeys networkId={networkId} apiKeys={query.data.apiKeys} loadError={query.error} onReload={query.refetch}/>;
}
