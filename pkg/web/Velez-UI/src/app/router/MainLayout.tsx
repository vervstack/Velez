import {Outlet, useNavigate, useLocation} from 'react-router-dom';
import {Tooltip} from "react-tooltip";

import cls from '@/app/router/MainLayout.module.css';
import Sidebar, {type NavId} from '@/widgets/sidebar/Sidebar';
import TopBar from '@/widgets/topbar/TopBar';
import {Routes} from '@/app/router/Routes';
import {serviceTypeToNavId} from '@/app/router/serviceNavId.ts';
import Dialog from "@/app/hooks/dialog/Dialog.tsx";
import {GetServiceByNameQuery} from "@/processes/queries/services.ts";
import {useListDindsQuery} from "@/processes/queries/dinds.ts";
import {useListVcnNetworksQuery} from "@/processes/queries/vcn.ts";
type ToolId = 'secrets' | 'config' | 'logs' | 'settings' | 'auth';

const NAV_TO_ROUTE: Record<NavId, string> = {
    controlplane: Routes.ControlPlane,
    vcn: Routes.VCN,
    networks: Routes.Networks,
    containers: Routes.Containers,
    services: Routes.Services,
    postgres: Routes.Postgres,
    registries: Routes.ContainerRegistry,
    runners: Routes.Runners,
    dinds: Routes.Dinds,
    s3: Routes.S3,
    dms: Routes.DMS,
    couchdb: Routes.Couchdb,
    clickhouse: Routes.Clickhouse,
    redis: Routes.Redis,
    haproxy: Routes.Haproxy,
    webservers: Routes.WebServers,
    transfer: Routes.Transfer,
    grafana: Routes.Grafana,
    loki: Routes.Loki,
    victoriametrics: Routes.VictoriaMetrics,
    tempo: Routes.Tempo,
};

const ROUTE_TO_NAV: Record<string, NavId> = {
    [Routes.ControlPlane]: 'controlplane',
    [Routes.VCN]: 'vcn',
    [Routes.Networks]: 'networks',
    [Routes.Containers]: 'containers',
    [Routes.Services]: 'services',
    [Routes.Postgres]: 'postgres',
    [Routes.ContainerRegistry]: 'registries',
    [Routes.Runners]: 'runners',
    [Routes.Dinds]: 'dinds',
    [Routes.S3]: 's3',
    [Routes.DMS]: 'dms',
    [Routes.Couchdb]: 'couchdb',
    [Routes.Clickhouse]: 'clickhouse',
    [Routes.Redis]: 'redis',
    [Routes.Haproxy]: 'haproxy',
    [Routes.WebServers]: 'webservers',
    [Routes.Transfer]: 'transfer',
    [Routes.Grafana]: 'grafana',
    [Routes.Loki]: 'loki',
    [Routes.VictoriaMetrics]: 'victoriametrics',
    [Routes.Tempo]: 'tempo',
};

const TOOL_TO_ROUTE: Record<ToolId, string> = {
    settings: Routes.Settings,
    auth: Routes.Auth,
    secrets: '',
    config: '',
    logs: '',
};

export default function MainLayout() {
    const navigate = useNavigate();
    const location = useLocation();

    const isServiceDetail = location.pathname.startsWith(`${Routes.Service}/`);
    const serviceKey = isServiceDetail
        ? decodeURIComponent(location.pathname.slice(Routes.Service.length + 1))
        : '';
    const serviceQuery = GetServiceByNameQuery(serviceKey, isServiceDetail);
    const dindsQuery = useListDindsQuery(isServiceDetail);
    const networksQuery = useListVcnNetworksQuery(isServiceDetail);

    const activeNav: NavId = isServiceDetail
        ? serviceTypeToNavId({
            labels: serviceQuery.data?.labels,
            serviceName: serviceKey,
            isDind: dindsQuery.data?.dinds?.some(dind => dind.name === serviceKey) ?? false,
            isVcn: networksQuery.data?.some(network => network.serviceName === serviceKey) ?? false,
        })
        : (ROUTE_TO_NAV[location.pathname] ?? 'services');

    function handleNavChange(id: NavId) {
        navigate(NAV_TO_ROUTE[id]);
    }

    function handleToolNav(id: ToolId) {
        const route = TOOL_TO_ROUTE[id];
        if (route) {
            navigate(route);
        }
    }

    return (
        <div className={cls.MainLayoutContainer}>
            <Sidebar
                activeNav={activeNav}
                onNavChange={handleNavChange}
                onToolNav={handleToolNav}
            />
            <div className={cls.ContentWithHeader}>
                <TopBar/>

                <main className={cls.ContentWrapper}>
                    <Outlet/>
                </main>
            </div>

            <Dialog/>
            <Tooltip id="root-tooltip" className={cls.AppTooltip}/>
        </div>
    );
}
