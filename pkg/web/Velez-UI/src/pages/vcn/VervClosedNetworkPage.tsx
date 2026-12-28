import {useSearchParams} from "react-router-dom"
import {Button} from "@vervstack/chures"

import type {VcnNetwork} from "@/app/api/velez/verv_closed_network.pb"
import {openCreateVcnNetworkDialog} from "@/dialogs/CreateVcnNetworkDialog/CreateVcnNetworkDialog.tsx"
import VcnNetworkDetails from "@/pages/vcn/components/VcnNetworkDetails/VcnNetworkDetails.tsx"
import VcnNetworkRow from "@/pages/vcn/components/VcnNetworkRow/VcnNetworkRow.tsx"
import InstanceListPage, {type InstanceListData} from "@/components/service/InstanceListPage/InstanceListPage.tsx"
import AvailableOnboardings from "@/widgets/AvailableOnboardings/AvailableOnboardings.tsx"
import {useListVcnNetworksQuery} from "@/processes/queries/vcn.ts"
import cls from "@/pages/vcn/VervClosedNetwork.module.css"

const COLUMNS = ["Network", "Source", "Status", "Peers", "Actions"]
const COLUMNS_TEMPLATE = "minmax(8rem, 1fr) 8rem 8rem 5rem auto"

interface VcnItemProps {
    item: VcnNetwork;
    onOpen: (networkId: string) => void;
}

function VcnListItem({item, onOpen}: VcnItemProps) {
    return <VcnNetworkRow item={item} onOpen={onOpen}/>
}

export default function VervClosedNetworkPage() {
    const [searchParams, setSearchParams] = useSearchParams()
    const networkId = searchParams.get("network")
    const networksQuery = useListVcnNetworksQuery()

    function useItems(): InstanceListData<VcnNetwork> {
        return {
            items: networksQuery.data ?? [],
            isLoading: networksQuery.isLoading,
            isError: networksQuery.isError,
            refetch: networksQuery.refetch,
        }
    }

    if (networkId) return (
        <div className={cls.VervClosedNetworkPageContainer}>
            <Button onClick={() => setSearchParams({})}>Back to networks</Button>
            <VcnNetworkDetails networkId={networkId}/>
        </div>
    )

    function handleOpen(id: string) { setSearchParams({network: id}) }

    return (
        <InstanceListPage
            title="Verv Closed Networks"
            noun="network"
            createLabel="Create VCN"
            onCreate={openCreateVcnNetworkDialog}
            useItems={useItems}
            getKey={(item) => item.id ?? ""}
            ItemComponent={VcnListItem}
            itemProps={{onOpen: handleOpen}}
            errorMessage="Failed to load Verv Closed Networks."
            columns={COLUMNS}
            columnsTemplate={COLUMNS_TEMPLATE}
            afterList={<AvailableOnboardings serviceType="headscale"/>}
        />
    )
}
