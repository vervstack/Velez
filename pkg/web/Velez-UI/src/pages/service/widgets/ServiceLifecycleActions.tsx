import {useListVcnNetworksQuery} from "@/processes/queries/vcn.ts";
import {useNavigate} from "react-router-dom";

import cls from "@/pages/service/widgets/ServiceLifecycleActions.module.css";
import {Toast, useToaster} from "@/app/hooks/toaster/Toaster.ts";
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx";
import {useUpgradeProgress} from "@/app/hooks/serviceUpgrade/UpgradeProgress.ts";
import {Routes} from "@/app/router/Routes.ts";
import {serviceService} from "@/processes/api/service.ts";
import {aasRouteForLabels} from "@/processes/mappings/aasRoutes.ts";
import {WEBSERVER_LABEL} from "@/processes/mappings/smerds.ts";
import {GetServiceByNameQuery, ListDeploymentsByServiceNameQuery} from "@/processes/queries/services.ts";
import {useIsConnectServicePending} from "@/processes/queries/vcn.ts"
import {DeploymentStatus} from "@/app/api/velez";
import Button from "@/components/base/Button.tsx";
import RemoveServiceDialog from "@/dialogs/RemoveServiceDialog/RemoveServiceDialog.tsx";
import RemoveWebServerDialog from "@/dialogs/RemoveWebServerDialog/RemoveWebServerDialog.tsx";
import WebServerReloadErrorDialog from "@/dialogs/WebServerReloadErrorDialog/WebServerReloadErrorDialog.tsx";
import TailscaleSidecarDialog from "@/dialogs/TailscaleSidecarDialog/TailscaleSidecarDialog.tsx"
import DeployMenu from "@/pages/service/widgets/DeployMenu.tsx";
import ServiceProxyButton from "@/pages/service/widgets/ServiceProxyButton.tsx";
import {useReloadWebServerMutation} from "@/processes/queries/webserver.ts";

import ThreeDotMenu, {MenuAction} from "@/components/complex/ThreeDotMenu/ThreeDotMenu.tsx";

interface Props {
    serviceName: string;
}

export default function ServiceLifecycleActions({serviceName}: Props) {
    const toaster = useToaster();
    const navigate = useNavigate();
    const {OpenDialog, CloseDialog} = useDialog();
    const serviceQuery = GetServiceByNameQuery(serviceName);
    const deploymentsQuery = ListDeploymentsByServiceNameQuery(serviceName);
    const {isInFlight} = useUpgradeProgress(serviceName);
    const isConnectingTailscale = useIsConnectServicePending(serviceName)
    const networksQuery = useListVcnNetworksQuery();
    const isVcnService = networksQuery.data?.some(network => network.serviceName === serviceName) ?? false;
    const isWebServer = serviceQuery.data?.labels?.includes(WEBSERVER_LABEL) ?? false;
    const reloadWebServer = useReloadWebServerMutation();

    const serviceState = serviceQuery.data?.status || DeploymentStatus.DEPLOYMENT_STATUS_UNKNOWN;

    function handleStop() {
        const toast: Toast = {title: "Service stopped", description: serviceName, level: "Info"} as Toast;
        serviceService.stopService(serviceName)
            .then(() => toaster.bake(toast))
            .catch(toaster.catchGrpc)
            .finally(() => window.location.reload());
    }

    function handleRestart() {
        const toast: Toast = {title: "Service restarted", description: serviceName, level: "Info"} as Toast;
        serviceService.restartService(serviceName)
            .then(() => toaster.bake(toast))
            .catch(toaster.catchGrpc)
            .finally(() => window.location.reload());
    }

    function openDeployMenu() {
        OpenDialog(
            <DeployMenu
                serviceName={serviceName}
                onDeploymentCreated={() => {
                    CloseDialog();
                    deploymentsQuery.refetch();
                }}
            />
        );
    }

    function openRemoveDialog() {
        if (serviceQuery.data?.labels?.includes(WEBSERVER_LABEL)) {
            OpenDialog(
                <RemoveWebServerDialog
                    serviceName={serviceName}
                    onClose={CloseDialog}
                    onRemoved={handleWebServerRemoved}
                />
            );
            return;
        }

        OpenDialog(
            <RemoveServiceDialog
                serviceName={serviceName}
                onCancel={CloseDialog}
                onRemoved={() => {
                    CloseDialog();
                    navigate(aasRouteForLabels(serviceQuery.data?.labels) ?? "/");
                }}
            />
        );
    }

    function handleWebServerRemoved() {
        CloseDialog();
        navigate(Routes.Services);
    }

    function openTailscaleDialog() {
        OpenDialog(<TailscaleSidecarDialog key={serviceName} serviceName={serviceName}/>)
    }

    function handleWebServerReload() {
        reloadWebServer.mutateAsync({name: serviceName})
            .then(() => {
                const toast: Toast = {title: "WebServer reloaded", description: serviceName, level: "Info"} as Toast;
                toaster.bake(toast);
            })
            .catch((e: Error) => {
                OpenDialog(
                    <WebServerReloadErrorDialog
                        serviceName={serviceName}
                        output={e.message}
                        onClose={CloseDialog}
                    />
                );
            });
    }

    const actions: MenuAction[] = [
        {label: "Stop", icon: "■", onClick: handleStop, disabled: isInFlight || serviceState != DeploymentStatus.RUNNING},
        {label: serviceState == DeploymentStatus.RUNNING ? "Restart" : "Start", icon: "↺", onClick: handleRestart, disabled: isInFlight},
        {label: "Deploy", icon: "+", onClick: openDeployMenu, disabled: isInFlight},
        {label: "Proxy", icon: "", content: <ServiceProxyButton serviceName={serviceName} isMenuItem/>},
        {label: "Remove", icon: "✕", onClick: openRemoveDialog, disabled: isInFlight, danger: true},
    ];

    return (
        <div className={cls.ServiceLifecycleActionsContainer}>
            <div className={cls.ExpandedActions}>
                <Button onClick={handleStop} disabled={isInFlight || serviceState != DeploymentStatus.RUNNING}>■ Stop</Button>
                <Button onClick={handleRestart} disabled={isInFlight}>{serviceState == DeploymentStatus.RUNNING ? '↺ Restart' : '▶ Start'}</Button>
                <Button onClick={openDeployMenu} disabled={isInFlight}>+ Deploy</Button>
                <ServiceProxyButton serviceName={serviceName}/>
                <Button variant="danger" onClick={openRemoveDialog} disabled={isInFlight}>✕ Remove</Button>
            </div>
            <div className={cls.CompactActions}><ThreeDotMenu label="Manage" actions={actions}/></div>
            {isWebServer && <Button onClick={handleWebServerReload} disabled={isInFlight || reloadWebServer.isPending || serviceState != DeploymentStatus.RUNNING}>↻ Reload</Button>}
            {!isVcnService && !networksQuery.isPending && <Button onClick={openTailscaleDialog} disabled={isInFlight || isConnectingTailscale}>VCN</Button>}
        </div>
    );
}
