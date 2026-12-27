import {ReactNode, useEffect} from "react";
import {useNavigate, useSearchParams} from "react-router-dom";

import cls from "@/pages/service/widgets/ServiceDetailLayout.module.css";
import {useToaster} from "@/app/hooks/toaster/Toaster.ts";
import {useBreadcrumbs} from "@/app/hooks/breadcrumbs/Breadcrumbs.ts";
import {deriveRunnerDisplayName} from "@/processes/mappings/runnerDisplay.ts";
import {GetServiceByNameQuery} from "@/processes/queries/services.ts";
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx";
import {ServiceTab, TabInfo, TABS, VCN_TABS} from "@/pages/service/widgets/tabs.ts";
import TabStrip from "@/pages/service/widgets/TabStrip.tsx";
import ServiceOverviewTab from "@/pages/service/widgets/ServiceOverviewTab.tsx";
import ServicePageSkeleton from "@/pages/service/widgets/ServicePageSkeleton.tsx";
import ServiceComingSoon from "@/pages/service/widgets/ServiceComingSoon.tsx";
import {useListVcnNetworksQuery} from "@/processes/queries/vcn.ts";
import VcnNetworkTab from "@/pages/service/widgets/VcnNetworkTab/VcnNetworkTab.tsx";

interface Props {
    serviceName: string;
    headerActions?: ReactNode;
    extraContent?: ReactNode;
    extraTabs?: TabInfo[];
    renderExtraTab?: (tab: ServiceTab) => ReactNode;
}

export default function ServiceDetailLayout(
    {serviceName, headerActions, extraContent, extraTabs, renderExtraTab}: Props
) {
    const navigate = useNavigate();
    const toaster = useToaster();
    const setCrumbs = useBreadcrumbs((s) => s.setCrumbs);
    const [searchParams, setSearchParams] = useSearchParams();

    const serviceQuery = GetServiceByNameQuery(serviceName);
    useEffect(function reportServiceError() {
        if (serviceQuery.error) toaster.catchGrpc(serviceQuery.error);
    }, [serviceQuery.error, toaster]);
    const service = serviceQuery.data;
    const networksQuery = useListVcnNetworksQuery();
    const network = networksQuery.data?.find(item => item.serviceName === serviceName);
    const tabs = network ? VCN_TABS : (extraTabs?.length ? [...TABS, ...extraTabs] : TABS);
    const activeTab = tabs.find(tab => tab.id === searchParams.get('tab'))?.id ?? 'overview';
    const displayName = service?.displayName || deriveRunnerDisplayName(serviceName);

    useEffect(function publishBreadcrumbs() {
        if (serviceName === "") return;
        setCrumbs([
            {label: "services", onClick: goToServices},
            {label: displayName},
        ]);
        return function clearBreadcrumbs() {
            setCrumbs([]);
        };
    }, [serviceName, displayName, setCrumbs]);

    function goToServices() {
        navigate("/");
    }

    function setActiveTab(tab: ServiceTab) {
        if (tab === activeTab) return;
        const nextParams = new URLSearchParams(searchParams);
        nextParams.set('tab', tab);
        setSearchParams(nextParams, {replace: false, preventScrollReset: true});
    }

    function renderTabContent() {
        if (activeTab === 'overview') return <ServiceOverviewTab serviceName={service?.name ?? serviceName}/>;
        if (renderExtraTab) return renderExtraTab(activeTab);
        if (!network?.id) return <ServiceComingSoon label={activeTab}/>;
        if (
            activeTab === 'users' || activeTab === 'routes' ||
            activeTab === 'peers' || activeTab === 'api-keys'
        ) {
            return <VcnNetworkTab key={`${network.id}:${activeTab}`} networkId={network.id} tab={activeTab}/>;
        }
        if (activeTab === 'acl') return <ServiceComingSoon label="ACL"/>;
        return <ServiceComingSoon label={activeTab}/>;
    }

    if (serviceName === "") {
        return (
            <div className={cls.ServiceDetailLayoutContainer}>
                <div className={cls.StatusMessage}>No service key provided.</div>
            </div>
        );
    }

    if (serviceQuery.isLoading) {
        return <ServicePageSkeleton/>;
    }

    if (serviceQuery.isError) {
        return (
            <div className={cls.ServiceDetailLayoutContainer}>
                <QueryErrorState message="Failed to load service." onRetry={serviceQuery.refetch}/>
            </div>
        );
    }

    if (!service || !service.name) {
        return (
            <div className={cls.ServiceDetailLayoutContainer}>
                <div className={cls.StatusMessage}>Service not found.</div>
            </div>
        );
    }

    return (
        <div className={cls.ServiceDetailLayoutContainer}>
            <div className={cls.ServicePageContentWrapper}>
                <div className={cls.PageActionsRow}>
                    <TabStrip activeTab={activeTab} setActiveTab={setActiveTab} isVcnService={!!network} tabs={tabs}/>
                    {activeTab === 'overview' && headerActions && <div className={cls.HeaderActions}>{headerActions}</div>}
                </div>

                {renderTabContent()}

                {activeTab === 'overview' && extraContent}
            </div>
        </div>
    );
}

