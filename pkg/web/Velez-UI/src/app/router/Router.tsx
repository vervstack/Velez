import {createBrowserRouter, Navigate} from "react-router-dom";

import HomePage from "@/pages/home/HomePage";
import ErrorPage from "@/pages/error/ErrorPage";
import ControlPlanePage from "@/pages/controlplane/ControlPlanePage.tsx";
import MainLayout from "@/app/router/MainLayout.tsx";
import AuthGate from "@/app/router/AuthGate.tsx";
import LoginPage from "@/pages/login/LoginPage.tsx";
import SmerdPage from "@/pages/smerd/SmerdPage.tsx";
import ContainerPage from "@/pages/container/ContainerPage.tsx";
import DeployPage from "@/pages/deploy/DeployPage.tsx";
import VervClosedNetworkPage from "@/pages/vcn/VervClosedNetworkPage.tsx";
import ContainersPage from "@/pages/containers/ContainersPage";
import ServicesPage from "@/pages/services/ServicesPage";
import NewServicePage from "@/pages/service/NewServicePage.tsx";
import ServiceRouteDispatch from "@/pages/service/ServiceRouteDispatch.tsx";
import SettingsPage from "@/pages/settings/SettingsPage.tsx";
import AuthPage from "@/pages/auth/AuthPage.tsx";
import PostgresPage from "@/pages/postgres/PostgresPage.tsx";
import ContainerRegistryPage from "@/pages/container-registry/ContainerRegistryPage.tsx";
import RunnersPage from "@/pages/runners/RunnersPage.tsx";
import DindsPage from "@/pages/dinds/DindsPage.tsx";
import HaproxyPage from "@/pages/haproxy/HaproxyPage.tsx";
import WebServersPage from "@/pages/webservers/WebServersPage.tsx";
import CouchdbPage from "@/pages/couchdb/CouchdbPage.tsx";
import ClickhousePage from "@/pages/clickhouse/ClickhousePage.tsx";
import RedisPage from "@/pages/redis/RedisPage.tsx";
import DmsPage from "@/pages/dms/DmsPage.tsx";
import S3Page from "@/pages/s3/S3Page.tsx";
import AutoUpdatePage from "@/pages/auto-update/AutoUpdatePage.tsx";
import NetworksPage from "@/pages/networks/NetworksPage.tsx";
import TransferPage from "@/pages/transfer/TransferPage.tsx";
import GrafanaPage from "@/pages/grafana/GrafanaPage.tsx";
import LokiPage from "@/pages/loki/LokiPage.tsx";
import VictoriaMetricsPage from "@/pages/victoria-metrics/VictoriaMetricsPage.tsx";
import TempoPage from "@/pages/tempo/TempoPage.tsx";
import {Routes, Arguments} from "@/app/router/Routes";

export {Routes, Arguments};

const router = createBrowserRouter([
    {
        path: Routes.Login,
        element: <LoginPage/>,
        errorElement: <ErrorPage/>,
    },
    {
        path: '/',
        element: <AuthGate/>,
        errorElement: <ErrorPage/>,
        children: [{
            element: <MainLayout/>,
            children: [
                {
                    index: true,
                    element: (<ServicesPage/>),
                },

            {
                path: Routes.Services,
                element: (<ServicesPage/>),
            },

            {
                path: "/apps",
                element: <Navigate to={Routes.Services} replace/>,
            },

            {
                path: Routes.Smerd,
                element: <HomePage/>,
            },

            {
                path: Routes.NewVervService,
                element: (<NewServicePage/>)
            },

            {
                path: Routes.Service + "/:" + Arguments.Key,
                element: (<ServiceRouteDispatch/>),
            },
            {
                path: Routes.Deploy,
                element: (<DeployPage/>)
            },
            {
                path: Routes.ControlPlane,
                element: (<ControlPlanePage/>),
            },
            {
                path: Routes.Grafana,
                element: (<GrafanaPage/>),
            },
            {
                path: Routes.Loki,
                element: (<LokiPage/>),
            },
            {
                path: Routes.VictoriaMetrics,
                element: (<VictoriaMetricsPage/>),
            },
            {
                path: Routes.Tempo,
                element: (<TempoPage/>),
            },

            {
                path: Routes.Containers,
                element: (<ContainersPage/>),
            },

            {
                path: Routes.Postgres,
                element: (<PostgresPage/>),
            },

            {
                path: Routes.ContainerRegistry,
                element: (<ContainerRegistryPage/>),
            },

            {
                path: Routes.Runners,
                element: (<RunnersPage/>),
            },

            {
                path: Routes.Dinds,
                element: (<DindsPage/>),
            },

            {
                path: Routes.Couchdb,
                element: (<CouchdbPage/>),
            },
            {
                path: Routes.Clickhouse,
                element: (<ClickhousePage/>),
            },

            {
                path: Routes.Redis,
                element: (<RedisPage/>),
            },

            {
                path: Routes.DMS,
                element: (<DmsPage/>),
            },

            {
                path: Routes.S3,
                element: (<S3Page/>),
            },

            {
                path: Routes.Haproxy,
                element: (<HaproxyPage/>),
            },

            {
                path: Routes.WebServers,
                element: (<WebServersPage/>),
            },

            {
                path: Routes.Transfer,
                element: (<TransferPage/>),
            },

            {
                path: Routes.AutoUpdate,
                element: (<AutoUpdatePage/>),
            },

            {
                path: Routes.Networks,
                element: (<NetworksPage/>)
            },

            {
                path: Routes.VCN,
                element: (<VervClosedNetworkPage/>)
            },

            {
                path: Routes.Auth,
                element: (<AuthPage/>),
            },

            {
                path: Routes.Settings,
                element: (<SettingsPage/>),
            },

            {
                path: Routes.Smerd + "/:" + Arguments.Name,
                element: (<SmerdPage/>),
            },

            {
                path: Routes.Container + "/:" + Arguments.Id,
                element: (<ContainerPage/>),
            },

            {
                path: '*',
                element: <Navigate to="/" replace/>,
            },
            ]
        }]
    },
]);

export default router
