import {useEffect, useMemo, useState} from 'react';
import {useNavigate} from 'react-router-dom';

import {Routes} from '@/app/router/Routes';
import SkeletonServiceCard from '@/components/service/SkeletonServiceCard';
import FilterBar from '@/components/filters/FilterBar.tsx';
import FilterSearch from '@/components/filters/FilterSearch.tsx';
import FilterCls from '@/components/filters/FilterBar.module.css';
import RegistrationFilterSelect from '@/pages/services/parts/RegistrationFilter/RegistrationFilter.tsx';
import ComposeFilterSelect from '@/pages/services/parts/ComposeFilter/ComposeFilter.tsx';
import {ComposeFilter, filterByCompose, sortComposeFirst} from '@/pages/services/processes/composeFilter.ts';
import ContainerSection from '@/pages/services/parts/ContainerSection/ContainerSection.tsx';
import {groupContainers} from '@/pages/services/processes/groupContainers.ts';
import {
    containersOfEntry,
    partitionByRegistration,
    RegistrationFilter,
} from '@/pages/services/processes/partitionByRegistration.ts';
import {useListContainersQuery} from '@/processes/queries/containers';
import {parseContainerSearch} from '@/processes/queries/parseContainerSearch';
import {ContainerFilter, ContainerFilterField} from '@/app/api/velez';
import {useToaster} from '@/app/hooks/toaster/Toaster';
import cls from '@/pages/containers/ContainersPage.module.css';

export default function ContainersPage() {
    const navigate = useNavigate();
    const toaster = useToaster();

    const [search, setSearch] = useState('');
    const [registrationFilter, setRegistrationFilter] = useState<RegistrationFilter>('all');
    const [composeFilter, setComposeFilter] = useState<ComposeFilter>('all');

    const containerQuery = useMemo(function computeContainerQuery() {
        return parseContainerSearch(search);
    }, [search]);

    const containerFilters: ContainerFilter[] | undefined = useMemo(function computeContainerFilters() {
        if (containerQuery.mode !== 'service' || containerQuery.value === '') return undefined;
        return [{field: ContainerFilterField.service, value: containerQuery.value}];
    }, [containerQuery]);

    const containersQuery = useListContainersQuery(containerFilters);
    useEffect(() => {
        if (containersQuery.error) toaster.catchGrpc(containersQuery.error);
    }, [containersQuery.error]);

    const filteredContainers = useMemo(function computeFilteredContainers() {
        const containers = containersQuery.data?.containers ?? [];
        if (containerQuery.mode === 'service') return containers;
        const q = containerQuery.value.toLowerCase();
        if (!q) return containers;
        return containers.filter(
            (c) => (c.name ?? '').toLowerCase().includes(q) || (c.imageName ?? '').toLowerCase().includes(q)
        );
    }, [containerQuery, containersQuery.data]);

    const containerLayout = useMemo(function computeContainerLayout() {
        return filterByCompose(groupContainers(filteredContainers), composeFilter);
    }, [filteredContainers, composeFilter]);

    const containerSections = useMemo(function computeContainerSections() {
        const partition = partitionByRegistration(containerLayout, registrationFilter);
        return {
            awaitingEnd: sortComposeFirst(partition.awaitingEnd),
            registered: sortComposeFirst(partition.registered),
            unregistered: sortComposeFirst(partition.unregistered),
        };
    }, [containerLayout, registrationFilter]);

    const visibleContainerCount = useMemo(function computeVisibleContainerCount() {
        return [...containerSections.registered, ...containerSections.unregistered, ...containerSections.awaitingEnd]
            .reduce((total, entry) => total + containersOfEntry(entry).length, 0);
    }, [containerSections]);

    function handleOpenContainer(id: string) {
        navigate(Routes.Container + '/' + id);
    }

    function handleFilterByService(serviceName: string) {
        setSearch(`service: ${serviceName}`);
    }

    const isSearching = search.trim() !== '' || registrationFilter !== 'all' || composeFilter !== 'all';
    const isEmpty = visibleContainerCount === 0;
    let content: React.ReactNode;
    if (containersQuery.isLoading) {
        content = (
            <>
                <SkeletonServiceCard/>
                <SkeletonServiceCard/>
                <SkeletonServiceCard/>
            </>
        );
    } else if (isEmpty) {
        content = (
            <div className={cls.empty}>
                {isSearching ? 'No containers match the filter.' : 'No containers on this node.'}
            </div>
        );
    } else {
        content = (
            <>
                {containerSections.awaitingEnd.length > 0 && (
                    <ContainerSection
                        title="Awaiting onboarding end"
                        entries={containerSections.awaitingEnd}
                        onOpen={handleOpenContainer}
                        onFilterByService={handleFilterByService}
                    />
                )}
                {containerSections.registered.length > 0 && (
                    <ContainerSection
                        title="Registered"
                        entries={containerSections.registered}
                        onOpen={handleOpenContainer}
                        onFilterByService={handleFilterByService}
                    />
                )}
                {containerSections.unregistered.length > 0 && (
                    <ContainerSection
                        title="Not onboarded"
                        entries={containerSections.unregistered}
                        onOpen={handleOpenContainer}
                        onFilterByService={handleFilterByService}
                    />
                )}
            </>
        );
    }

    return (
        <div className={cls.ContainersPageContainer}>
            <FilterBar>
                <FilterSearch value={search} onChange={setSearch} placeholder="Filter containers…" ariaLabel="Filter containers"/>
                <RegistrationFilterSelect value={registrationFilter} onChange={setRegistrationFilter}/>
                <ComposeFilterSelect value={composeFilter} onChange={setComposeFilter}/>
                <span className={FilterCls.count}>{visibleContainerCount} containers</span>
            </FilterBar>
            <div className={cls.grid}>
                {content}
            </div>
        </div>
    );
}
