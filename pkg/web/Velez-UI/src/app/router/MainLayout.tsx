import {Outlet, useNavigate, useLocation} from 'react-router-dom';
import {Tooltip} from "react-tooltip";

import cls from '@/app/router/MainLayout.module.css';
import Sidebar from '@/widgets/sidebar/Sidebar';
import TopBar from '@/widgets/topbar/TopBar';
import Toaster from '@/segments/Toaster';
import {Routes} from '@/app/router/Routes';
import Dialog from "@/app/hooks/dialog/Dialog.tsx";

type NavId = 'controlplane' | 'vcn' | 'networks' | 'deployments' | 'services' | 'postgres' | 'registries' | 'runners' | 'dinds' | 's3' | 'dms' | 'couchdb' | 'haproxy' | 'webservers' | 'transfer';
type ToolId = 'secrets' | 'config' | 'logs' | 'settings';

const NAV_TO_ROUTE: Record<NavId, string> = {
    controlplane: Routes.ControlPlane,
    vcn: Routes.VCN,
    networks: Routes.Networks,
    deployments: Routes.Deployments,
    services: Routes.Services,
    postgres: Routes.Postgres,
    registries: Routes.ContainerRegistry,
    runners: Routes.Runners,
    dinds: Routes.Dinds,
    s3: Routes.S3,
    dms: Routes.DMS,
    couchdb: Routes.Couchdb,
    haproxy: Routes.Haproxy,
    webservers: Routes.WebServers,
    transfer: Routes.Transfer,
};

const ROUTE_TO_NAV: Record<string, NavId> = {
    [Routes.ControlPlane]: 'controlplane',
    [Routes.VCN]: 'vcn',
    [Routes.Networks]: 'networks',
    [Routes.Deployments]: 'deployments',
    [Routes.Services]: 'services',
    [Routes.Postgres]: 'postgres',
    [Routes.ContainerRegistry]: 'registries',
    [Routes.Runners]: 'runners',
    [Routes.Dinds]: 'dinds',
    [Routes.S3]: 's3',
    [Routes.DMS]: 'dms',
    [Routes.Couchdb]: 'couchdb',
    [Routes.Haproxy]: 'haproxy',
    [Routes.WebServers]: 'webservers',
    [Routes.Transfer]: 'transfer',
};

const TOOL_TO_ROUTE: Record<ToolId, string> = {
    settings: Routes.Settings,
    secrets: '',
    config: '',
    logs: '',
};

export default function MainLayout() {
    const navigate = useNavigate();
    const location = useLocation();

    const activeNav: NavId = ROUTE_TO_NAV[location.pathname] ?? 'services';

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
            <Toaster/>
            <Tooltip id="root-tooltip" className={cls.AppTooltip}/>
        </div>
    );
}
