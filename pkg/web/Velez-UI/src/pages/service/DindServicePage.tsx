import {useCallback} from "react"
import {useParams} from "react-router-dom"

import ServiceDetailLayout from "@/pages/service/widgets/ServiceDetailLayout.tsx"
import ServiceLifecycleActions from "@/pages/service/widgets/ServiceLifecycleActions.tsx"
import DindCertificateSection from "@/pages/service/widgets/DindCertificateSection.tsx"
import DindExposureSection from "@/pages/service/widgets/DindExposureSection.tsx"
import DindContainersTab from "@/pages/service/widgets/DindContainersTab.tsx"
import {CertificateIcon, PeersIcon, PortExposureIcon} from "@/pages/service/widgets/tabIcons.tsx"
import type {ServiceTab, TabInfo} from "@/pages/service/widgets/tabs.ts"

const dindTabs: TabInfo[] = [
    {id: "certificate", label: "Certificate", icon: CertificateIcon},
    {id: "ports", label: "Port exposure", icon: PortExposureIcon},
    {id: "containers", label: "Containers", icon: PeersIcon},
]

export default function DindServicePage() {
    const params = useParams<Record<string, string>>()
    const key = params["key"] || ""
    const environment = undefined
    const renderExtraTab = useCallback((tab: ServiceTab) => {
        if (tab === "certificate") return <DindCertificateSection name={key} environment={environment}/>
        if (tab === "ports") return <DindExposureSection name={key} environment={environment}/>
        if (tab === "containers") return <DindContainersTab name={key} environment={environment}/>
        return null
    }, [key, environment])
    return <ServiceDetailLayout serviceName={key} headerActions={<ServiceLifecycleActions serviceName={key}/>}
        extraTabs={dindTabs} renderExtraTab={renderExtraTab}/>
}
