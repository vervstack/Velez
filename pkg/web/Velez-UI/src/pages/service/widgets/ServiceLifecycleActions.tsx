import {ConfirmDialog} from "@vervstack/chures";
import {DropCouchdbInstanceMutation} from "@/processes/queries/couchdb.ts";
import {DropS3InstanceMutation} from "@/processes/queries/s3.ts";
import {useDropHaproxyInstanceMutation} from "@/processes/queries/haproxy.ts";
import {DropDindMutation, useListDindsQuery} from "@/processes/queries/dinds.ts";
import {useDropVcnNetworkMutation} from "@/processes/queries/vcn.ts";
import {s3InstanceNameOf} from "@/processes/mappings/s3.ts";
import PgInstanceDropDialog from "@/dialogs/PgInstanceDropDialog/PgInstanceDropDialog.tsx";
import RunnerDropDialog from "@/dialogs/RunnerDropDialog/RunnerDropDialog.tsx";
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
    const {OpenDialog, CloseDialog, LockClosing, UnlockClosing} = useDialog();
    const serviceQuery = GetServiceByNameQuery(serviceName);
    const deploymentsQuery = ListDeploymentsByServiceNameQuery(serviceName);
    const {isInFlight} = useUpgradeProgress(serviceName);
    const isConnectingTailscale = useIsConnectServicePending(serviceName)
    const networksQuery = useListVcnNetworksQuery();
    const vcnNetwork = networksQuery.data?.find(network => network.serviceName === serviceName && network.source === "deployed");
    const isVcnService = networksQuery.data?.some(network => network.serviceName === serviceName) ?? false;
    const dindsQuery = useListDindsQuery();
    const isDind = dindsQuery.data?.dinds?.some(dind => dind.name === serviceName) ?? false;
    const dropCouchdb = DropCouchdbInstanceMutation();
    const dropS3 = DropS3InstanceMutation();
    const dropHaproxy = useDropHaproxyInstanceMutation();
    const dropDind = DropDindMutation();
    const dropVcn = useDropVcnNetworkMutation();
    const labels = serviceQuery.data?.labels ?? [];
    const s3Name = labels.includes("service-s3") ? s3InstanceNameOf(serviceName) : undefined;
    const haproxyName = labels.includes("service-haproxy") && serviceName.startsWith("haproxy_") ? serviceName.slice("haproxy_".length) : "";
    const isCouchdb = labels.includes("service-couchdb");
    const isPostgres = labels.includes("service-pgaas");
    const isRunner = labels.includes("service-runner-github") || labels.includes("service-runner-gitlab");
    const canDrop = Boolean(isCouchdb || vcnNetwork?.id || isDind || isPostgres || isRunner || s3Name || haproxyName);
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

    function openDropDialog() {
        if (isCouchdb) {
            function confirmDropCouchdb() {
                return dropCouchdb.mutateAsync(serviceName).then(() => { CloseDialog(); navigate(Routes.Couchdb); }).catch(toaster.catchGrpc);
            }
            OpenDialog(<ConfirmDialog danger title="Drop CouchDB instance?"
                message={`${serviceName} and its data volume will be permanently deleted. This cannot be undone.`}
                confirmLabel="Drop" onConfirm={confirmDropCouchdb} onClose={CloseDialog}/>);
            return;
        }
        if (isPostgres) {
            OpenDialog(<PgInstanceDropDialog name={serviceName} onDropped={() => navigate(Routes.Postgres)}/>);
            return;
        }
        if (isRunner) {
            OpenDialog(<RunnerDropDialog name={serviceName} onDropped={() => navigate(Routes.Runners)}/>);
            return;
        }
        if (vcnNetwork?.id) {
            const name = vcnNetwork.name || vcnNetwork.id || "Unnamed network";
            const networkId = vcnNetwork.id;
            function confirmDropNetwork() {
                LockClosing();
                return dropVcn.mutateAsync(networkId).then(() => {
                    UnlockClosing();
                    CloseDialog();
                    toaster.bake({title: "Network dropped", description: name, level: "Info"});
                    navigate(Routes.VCN);
                }).catch(toaster.catchGrpc).finally(UnlockClosing);
            }
            OpenDialog(<ConfirmDialog danger title="Drop network?"
                message={`Dropping ${name} deletes its Headscale data, peers, and API keys.`}
                confirmLabel="Drop network" onConfirm={confirmDropNetwork} onClose={CloseDialog}/>);
            return;
        }
        if (s3Name) {
            const instanceName = s3Name;
            function confirmDropS3() {
                return dropS3.mutateAsync(instanceName).then(() => { CloseDialog(); navigate(Routes.S3); }).catch(toaster.catchGrpc);
            }
            OpenDialog(<ConfirmDialog danger title="Drop S3 instance?"
                message={`${s3Name} and every bucket and key in it will be removed. This cannot be undone.`}
                confirmLabel="Drop" onConfirm={confirmDropS3} onClose={CloseDialog}/>);
            return;
        }
        if (haproxyName) {
            function confirmDropHaproxy() {
                return dropHaproxy.mutateAsync(haproxyName).then(() => { CloseDialog(); navigate(Routes.Haproxy); }).catch(toaster.catchGrpc);
            }
            OpenDialog(<ConfirmDialog danger title="Drop HAProxy instance?"
                message={`Drop ${haproxyName} and its configuration? This action cannot be undone.`}
                confirmLabel="Drop" onConfirm={confirmDropHaproxy} onClose={CloseDialog}/>);
            return;
        }
        if (isDind) {
            function confirmDropDind() {
                return dropDind.mutateAsync(serviceName).then(() => { CloseDialog(); navigate(Routes.Dinds); }).catch(toaster.catchGrpc);
            }
            OpenDialog(<ConfirmDialog danger title="Drop Docker daemon?"
                message={`${serviceName} will be removed. Runners that use it stop working.`}
                confirmLabel="Drop" onConfirm={confirmDropDind} onClose={CloseDialog}/>);
        }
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

    if (canDrop) actions.push({label: "Drop", icon: "✕", onClick: openDropDialog, disabled: isInFlight, danger: true});

    return (
        <div className={cls.ServiceLifecycleActionsContainer}>
            <div className={cls.ExpandedActions}>
                <Button onClick={handleStop} disabled={isInFlight || serviceState != DeploymentStatus.RUNNING}>■ Stop</Button>
                <Button onClick={handleRestart} disabled={isInFlight}>{serviceState == DeploymentStatus.RUNNING ? '↺ Restart' : '▶ Start'}</Button>
                <Button onClick={openDeployMenu} disabled={isInFlight}>+ Deploy</Button>
                <ServiceProxyButton serviceName={serviceName}/>
                <Button variant="danger" onClick={openRemoveDialog} disabled={isInFlight}>✕ Remove</Button>
                {canDrop && <Button variant="danger" onClick={openDropDialog} disabled={isInFlight}>✕ Drop</Button>}
            </div>
            <div className={cls.CompactActions}><ThreeDotMenu label="Manage" actions={actions}/></div>
            {isWebServer && <Button onClick={handleWebServerReload} disabled={isInFlight || reloadWebServer.isPending || serviceState != DeploymentStatus.RUNNING}>↻ Reload</Button>}
            {!isVcnService && !networksQuery.isPending && <Button onClick={openTailscaleDialog} disabled={isInFlight || isConnectingTailscale}>VCN</Button>}
        </div>
    );
}
