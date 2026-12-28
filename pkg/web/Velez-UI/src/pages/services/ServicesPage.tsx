import {useListVcnNetworksQuery} from "@/processes/queries/vcn.ts";
import { useMemo, useState, useEffect } from 'react';
import { useNavigate } from 'react-router-dom';

import ServiceCard from '@/components/services/ServiceCard';
import SkeletonServiceCard from '@/components/service/SkeletonServiceCard';
import ServicesEmptyState from '@/pages/services/parts/ServicesEmptyState/ServicesEmptyState';
import { Routes } from '@/app/router/Routes';
import { SERVICES_QUERY_KEY, useListServicesQuery } from '@/processes/queries/services';
import { useListSmerdsQuery } from '@/processes/queries/smerds';
import { mapServiceToListItem, ServiceListItem } from '@/processes/mappings/smerds';
import { useToaster } from '@/app/hooks/toaster/Toaster';
import { useDialog } from '@/app/hooks/dialog/Dialog.tsx';
import CreateServiceDialog from '@/dialogs/CreateServiceDialog/CreateServiceDialog.tsx';
import ProvisioningRow from '@/widgets/ProvisioningRow/ProvisioningRow.tsx';
import { useInvalidateOnDialogClose } from '@/app/hooks/InvalidateOnDialogClose.ts';
import type { ProvisioningTask } from '@/app/api/velez/velez_common.pb';
import {
    filterProvisioningBySearch,
    isServiceProvisioning,
} from '@/pages/services/processes/serviceProvisioning.ts';
import cls from '@/pages/services/ServicesPage.module.css';
import PendingWebServerAdoptions from '@/pages/services/parts/PendingWebServerAdoptions/PendingWebServerAdoptions.tsx';
import AvailableOnboardings from "@/widgets/AvailableOnboardings/AvailableOnboardings.tsx"
import FilterBar from '@/components/filters/FilterBar.tsx';
import FilterSearch from '@/components/filters/FilterSearch.tsx';
import FilterSegmented from '@/components/filters/FilterSegmented.tsx';
import FilterButton from '@/components/filters/FilterButton.tsx';
import FilterCls from '@/components/filters/FilterBar.module.css';

const INCLUDE_INTERNAL_KEY = 'services.includeInternal';

const SCOPE_OPTIONS = [
    {value: 'user', content: 'Services'},
    {value: 'all', content: 'All + VervStack'},
];

function readIncludeInternal(): boolean {
    try {
        return localStorage.getItem(INCLUDE_INTERNAL_KEY) === 'true';
    } catch {
        return false;
    }
}

function writeIncludeInternal(value: boolean) {
    try {
        localStorage.setItem(INCLUDE_INTERNAL_KEY, String(value));
    } catch {
        // localStorage unavailable (private mode, blocked) — non-fatal.
    }
}

export default function ServicesPage() {
    const navigate = useNavigate();
    const toaster = useToaster();
    const {OpenDialog} = useDialog();

    const [search, setSearch] = useState('');
    const [includeInternal, setIncludeInternal] = useState(readIncludeInternal);

    useInvalidateOnDialogClose(SERVICES_QUERY_KEY);

    const servicesQuery = useListServicesQuery(includeInternal);
    const networksQuery = useListVcnNetworksQuery();
    useEffect(() => {
        if (servicesQuery.error) toaster.catchGrpc(servicesQuery.error);
    }, [servicesQuery.error]);

    const smerdsQuery = useListSmerdsQuery();
    useEffect(() => {
        if (smerdsQuery.error) toaster.catchGrpc(smerdsQuery.error);
    }, [smerdsQuery.error]);

    const services: ServiceListItem[] = useMemo(function computeServices() {
        const smerds = smerdsQuery.data?.smerds ?? [];
        return (servicesQuery.data?.services ?? []).map(function toItem(s) {
            const item = mapServiceToListItem(s, smerds);
            return networksQuery.data?.some(network => network.serviceName === item.name)
                ? {...item, subtitle: "VCN", icon: "headscale" as const}
                : item;
        });
    }, [servicesQuery.data, smerdsQuery.data, networksQuery.data]);

    const provisioningTasks = servicesQuery.data?.provisioning;

    const visibleServices = useMemo(function computeVisibleServices() {
        const tasks = provisioningTasks ?? [];
        return services.filter((s) => !isServiceProvisioning(s.name, tasks));
    }, [services, provisioningTasks]);

    const filtered = useMemo(function computeFiltered() {
        const q = search.trim().toLowerCase();
        if (!q) return visibleServices;
        return visibleServices.filter(
            (s) => s.name.toLowerCase().includes(q)
                || s.displayName.toLowerCase().includes(q)
                || s.image.toLowerCase().includes(q)
        );
    }, [search, visibleServices]);

    const filteredTasks = useMemo(function computeFilteredTasks() {
        return filterProvisioningBySearch(provisioningTasks ?? [], search);
    }, [search, provisioningTasks]);

    function handleScopeChange(value: string) {
        const next = value === 'all';
        setIncludeInternal(next);
        writeIncludeInternal(next);
    }

    function handleOpen(name: string) {
        navigate(Routes.Service + '/' + name);
    }

    function handleDeploy(name: string) {
        navigate(Routes.Service + '/' + name);
    }

    function handleCreate() {
        OpenDialog(<CreateServiceDialog/>);
    }

    function renderProvisioningRow(task: ProvisioningTask) {
        return (
            <ProvisioningRow
                key={task.taskId}
                task={task}
                noun="service"
                queryKey={SERVICES_QUERY_KEY}
            />
        );
    }

    const isEmpty = services.length === 0 && (provisioningTasks ?? []).length === 0;
    const countLabel = `${filtered.length + filteredTasks.length} services`;

    let gridContent: React.ReactNode;
    if (servicesQuery.isLoading) {
        gridContent = (
            <>
                <SkeletonServiceCard/>
                <SkeletonServiceCard/>
                <SkeletonServiceCard/>
            </>
        );
    } else if (isEmpty) {
        gridContent = (
            <ServicesEmptyState includeInternal={includeInternal} onCreate={handleCreate}/>
        );
    } else {
        gridContent = (
            <>
                {filteredTasks.map(renderProvisioningRow)}
                {filtered.map(function renderCard(service) {
                    return (
                        <ServiceCard
                            key={service.name}
                            service={service}
                            onOpen={handleOpen}
                            onDeploy={handleDeploy}
                        />
                    );
                })}
            </>
        );
    }

    return (
        <div className={cls.ServicesPageContainer}>
            <FilterBar
                actions={!isEmpty && !servicesQuery.isLoading ? (
                    <FilterButton variant="primary" onClick={handleCreate}>
                        Create service
                    </FilterButton>
                ) : undefined}
            >
                <FilterSearch
                    value={search} onChange={setSearch}
                    placeholder="Filter services…" ariaLabel="Filter services"
                />
                <FilterSegmented
                    options={SCOPE_OPTIONS} value={includeInternal ? 'all' : 'user'}
                    onChange={handleScopeChange}
                />
                <span className={FilterCls.count}>{countLabel}</span>
            </FilterBar>
            <div className={cls.grid}>
                <PendingWebServerAdoptions search={search}/>
                <AvailableOnboardings search={search}/>
                {gridContent}
            </div>
        </div>
    );
}
