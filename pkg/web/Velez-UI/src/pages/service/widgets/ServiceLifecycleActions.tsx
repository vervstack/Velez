import type {Ref} from "react";
import {useNavigate} from "react-router-dom";
import {ChevronDownIcon, Dropdown} from "@vervstack/chures";

import cls from "@/pages/service/widgets/ServiceLifecycleActions.module.css";
import {Toast, useToaster} from "@/app/hooks/toaster/Toaster.ts";
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx";
import {useUpgradeProgress} from "@/app/hooks/serviceUpgrade/UpgradeProgress.ts";
import {serviceService} from "@/processes/api/service.ts";
import {WEBSERVER_LABEL} from "@/processes/mappings/smerds.ts";
import {GetServiceByNameQuery} from "@/processes/queries/services.ts";
import {DeploymentStatus} from "@/app/api/velez";
import Button from "@/components/base/Button.tsx";
import RefreshIcon from "@/components/base/icons/RefreshIcon.tsx";
import PlayIcon from "@/components/base/icons/PlayIcon.tsx";
import StopIcon from "@/components/base/icons/StopIcon.tsx";
import WebServerReloadErrorDialog from "@/dialogs/WebServerReloadErrorDialog/WebServerReloadErrorDialog.tsx";
import RedisDropDialog from "@/dialogs/RedisDropDialog/RedisDropDialog.tsx";
import AlertTriangleIcon from "@/components/base/icons/AlertTriangleIcon.tsx";
import {useReloadWebServerMutation} from "@/processes/queries/webserver.ts";
import {Routes} from "@/app/router/Routes.ts";
import {aasRouteForLabels} from "@/processes/mappings/aasRoutes.ts";
import ClickhouseDropDialog from "@/dialogs/ClickhouseDropDialog/ClickhouseDropDialog.tsx";
import ObservabilityDropDialog, {
    observabilityDropEngineForLabels,
} from "@/dialogs/ObservabilityDropDialog/ObservabilityDropDialog.tsx";

interface Props { serviceName: string }

type ActionId = "stop" | "start" | "reload" | "drop";

export default function ServiceLifecycleActions({serviceName}: Props) {
    const toaster = useToaster();
    const {OpenDialog, CloseDialog} = useDialog();
    const navigate = useNavigate();
    const serviceQuery = GetServiceByNameQuery(serviceName);
    const {isInFlight} = useUpgradeProgress(serviceName);
    const reloadWebServer = useReloadWebServerMutation();
    const running = serviceQuery.data?.status === DeploymentStatus.RUNNING;
    const isWebServer = serviceQuery.data?.labels?.includes(WEBSERVER_LABEL) ?? false;
    const isClickhouse = serviceQuery.data?.labels?.includes("service-clickhouse") ?? false;
    const isRedis = serviceQuery.data?.labels?.includes("service-redis") ?? false;
    const labels = serviceQuery.data?.labels;
    const observabilityEngine = observabilityDropEngineForLabels(labels);
    const reloadDisabled = isInFlight || reloadWebServer.isPending || !running;

    const options = [
        running
            ? {id: "stop" as ActionId, name: "Stop"}
            : {id: "start" as ActionId, name: "Start"},
    ];
    if (isWebServer) options.push({id: "reload" as ActionId, name: "Reload"});
    if (isClickhouse || isRedis || observabilityEngine) options.push({id: "drop" as ActionId, name: "Drop"});

    function handleStop() {
        const toast: Toast = {title: "Service stopped", description: serviceName, level: "Info"} as Toast;
        serviceService.stopService(serviceName).then(() => toaster.bake(toast)).catch(toaster.catchGrpc)
            .finally(() => window.location.reload());
    }
    function handleRestart() {
        const toast: Toast = {title: "Service restarted", description: serviceName, level: "Info"} as Toast;
        serviceService.restartService(serviceName).then(() => toaster.bake(toast)).catch(toaster.catchGrpc)
            .finally(() => window.location.reload());
    }
    function handleDrop() {
        if (isRedis) {
            OpenDialog(<RedisDropDialog serviceName={serviceName}/>);
            return;
        }
        if (isClickhouse) {
            OpenDialog(<ClickhouseDropDialog name={serviceName} onDropped={handleDropped}/>);
            return;
        }
        if (observabilityEngine) {
            const bareName = serviceName.replace(/^(grafana|loki|victoriametrics|tempo)_/, "");
            OpenDialog(
                <ObservabilityDropDialog
                    engine={observabilityEngine}
                    name={bareName}
                    serviceName={serviceName}
                />,
            );
        }
    }
    function handleReload() {
        reloadWebServer.mutateAsync({name: serviceName})
            .then(() => toaster.bake({title: "WebServer reloaded", description: serviceName, level: "Info"} as Toast))
            .catch((e: Error) => OpenDialog(<WebServerReloadErrorDialog serviceName={serviceName} output={e.message} onClose={CloseDialog}/>));
    }
    function handleDropped() {
        navigate(aasRouteForLabels(serviceQuery.data?.labels) ?? Routes.Clickhouse);
    }
    function handleChange(ids: string[]) {
        const id = ids[0];
        if (id === "stop") handleStop();
        else if (id === "start") handleRestart();
        else if (id === "reload" && !reloadDisabled) handleReload();
        else if (id === "drop" && (isRedis || isClickhouse || observabilityEngine)) handleDrop();
    }
    function optionIcon(id: string) {
        if (id === "drop") return <AlertTriangleIcon className={cls.StopOptionIcon}/>;
        if (id === "stop") return <StopIcon className={cls.StopOptionIcon}/>;
        if (id === "start") return <PlayIcon className={cls.StartOptionIcon}/>;
        return <RefreshIcon className={cls.ReloadOptionIcon}/>;
    }

    return <div className={cls.ServiceLifecycleActionsContainer}>
        <Dropdown
            className={cls.LifecycleDropdown}
            options={options}
            value={[]}
            onChange={handleChange}
            portal={false}
            glass={false}
            renderOption={(opt, state) => {
                const id = (typeof opt === "string" ? opt : opt.id) as ActionId;
                const label = typeof opt === "string" ? opt : opt.name;
                const disabled = id === "reload" ? reloadDisabled : isInFlight;
                return (
                    <div
                        role="option"
                        aria-selected={false}
                        aria-disabled={disabled}
                        className={cls.MenuOption}
                        onMouseDown={(e) => {
                            e.preventDefault();
                            if (!disabled) state.onPick();
                        }}
                    >
                        {optionIcon(id)}
                        <span>{label}</span>
                    </div>
                );
            }}
        >
            {({toggleOpen, triggerProps}) => (
                <div className={cls.SplitButton}>
                    <Button size="action" onClick={handleRestart} disabled={isInFlight} leftIcon={<RefreshIcon/>}>
                        Restart
                    </Button>
                    <span
                        ref={triggerProps.ref as unknown as Ref<HTMLSpanElement>}
                        className={cls.ChevronAnchor}
                    >
                        <Button
                            size="action"
                            nopadding
                            className={cls.ChevronButton}
                            onClick={toggleOpen}
                            disabled={isInFlight}
                            ariaLabel="Service actions"
                            leftIcon={<ChevronDownIcon/>}
                        />
                    </span>
                </div>
            )}
        </Dropdown>
    </div>;
}
