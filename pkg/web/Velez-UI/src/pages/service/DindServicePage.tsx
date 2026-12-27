import {useCallback} from "react"
import {useParams} from "react-router-dom"

import {useEnvironmentStore} from "@/app/hooks/environment/Environment.ts"
import ServiceDetailLayout from "@/pages/service/widgets/ServiceDetailLayout.tsx"
import ServiceLifecycleActions from "@/pages/service/widgets/ServiceLifecycleActions.tsx"
import DindCertificateSection from "@/pages/service/widgets/DindCertificateSection.tsx"
import DindExposureSection from "@/pages/service/widgets/DindExposureSection.tsx"
import DindContainersTab from "@/pages/service/widgets/DindContainersTab.tsx"
import {PeersIcon} from "@/pages/service/widgets/tabIcons.tsx"
import type {ServiceTab, TabInfo} from "@/pages/service/widgets/tabs.ts"

const dindTabs: TabInfo[] = [{id: "containers", label: "Containers", icon: PeersIcon}]

export default function DindServicePage() {
    const params = useParams<Record<string, string>>()
    const key = params["key"] || ""
    const environment = useEnvironmentStore(state => state.selectedEnvironment) || undefined
    const renderExtraTab = useCallback((tab: ServiceTab) => tab === "containers" ?
        <DindContainersTab name={key} environment={environment}/> : null, [key, environment])
    return <ServiceDetailLayout serviceName={key} headerActions={<ServiceLifecycleActions serviceName={key}/>}
        extraTabs={dindTabs} renderExtraTab={renderExtraTab} extraContent={<>
            <DindCertificateSection name={key} environment={environment}/>
            <DindExposureSection name={key} environment={environment}/>
        </>}/>
}
