import {useSearchParams} from "react-router-dom"
import VcnNetworkDetails from "@/pages/vcn/components/VcnNetworkDetails/VcnNetworkDetails.tsx"
import {Button} from "@vervstack/chures"

import {openCreateVcnNetworkDialog} from "@/dialogs/CreateVcnNetworkDialog/CreateVcnNetworkDialog.tsx"
import VcnNetworkList from "@/pages/vcn/components/VcnNetworkList/VcnNetworkList.tsx"
import AvailableOnboardings from "@/widgets/AvailableOnboardings/AvailableOnboardings.tsx"
import cls from "@/pages/vcn/VervClosedNetwork.module.css"

export default function VervClosedNetworkPage() {
    const [searchParams, setSearchParams] = useSearchParams()
    const networkId = searchParams.get("network")
    if (networkId) return <div className={cls.VervClosedNetworkPageContainer}><Button onClick={() => setSearchParams({})}>Back to networks</Button><VcnNetworkDetails networkId={networkId}/></div>

    function handleOpen(id: string) { setSearchParams({network: id}) }
    return (
        <div className={cls.VervClosedNetworkPageContainer}>
            <header className={cls.Toolbar}>
                <h1 className={cls.PageTitle}>Verv Closed Networks</h1>
                <Button variant="primary" onClick={openCreateVcnNetworkDialog}>Create network</Button>
            </header>
            <VcnNetworkList onOpen={handleOpen}/>
            <AvailableOnboardings serviceType="headscale"/>
        </div>
    )
}
