import {useEffect, useRef, useState} from "react";
import {createPortal} from "react-dom";
import cls from "@/pages/service/widgets/ServiceLifecycleActions.module.css";
import {Toast, useToaster} from "@/app/hooks/toaster/Toaster.ts";
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx";
import {useUpgradeProgress} from "@/app/hooks/serviceUpgrade/UpgradeProgress.ts";
import {serviceService} from "@/processes/api/service.ts";
import {WEBSERVER_LABEL} from "@/processes/mappings/smerds.ts";
import {GetServiceByNameQuery} from "@/processes/queries/services.ts";
import {DeploymentStatus} from "@/app/api/velez";
import Button from "@/components/base/Button.tsx";
import WebServerReloadErrorDialog from "@/dialogs/WebServerReloadErrorDialog/WebServerReloadErrorDialog.tsx";
import {useReloadWebServerMutation} from "@/processes/queries/webserver.ts";

interface Props { serviceName: string }

export default function ServiceLifecycleActions({serviceName}: Props) {
    const toaster = useToaster();
    const {OpenDialog, CloseDialog} = useDialog();
    const serviceQuery = GetServiceByNameQuery(serviceName);
    const {isInFlight} = useUpgradeProgress(serviceName);
    const reloadWebServer = useReloadWebServerMutation();
    const [open, setOpen] = useState(false);
    const container = useRef<HTMLDivElement>(null);
    const menu = useRef<HTMLDivElement>(null);
    const [position, setPosition] = useState({top: 0, right: 0});
    const running = serviceQuery.data?.status === DeploymentStatus.RUNNING;
    const isWebServer = serviceQuery.data?.labels?.includes(WEBSERVER_LABEL) ?? false;

    useEffect(() => {
        function handleOutside(event: MouseEvent) {
            if (!container.current?.contains(event.target as Node) && !menu.current?.contains(event.target as Node)) setOpen(false);
        }
        function handleKey(event: KeyboardEvent) {
            if (event.key === "Escape") setOpen(false);
        }
        document.addEventListener("mousedown", handleOutside);
        document.addEventListener("keydown", handleKey);
        return () => {
            document.removeEventListener("mousedown", handleOutside);
            document.removeEventListener("keydown", handleKey);
        };
    }, []);

    function toggleMenu() {
        const rect = container.current?.getBoundingClientRect();
        if (rect) setPosition({top: rect.bottom, right: window.innerWidth - rect.right});
        setOpen(!open);
    }

    function handleStop() {
        setOpen(false);
        const toast: Toast = {title: "Service stopped", description: serviceName, level: "Info"} as Toast;
        serviceService.stopService(serviceName).then(() => toaster.bake(toast)).catch(toaster.catchGrpc)
            .finally(() => window.location.reload());
    }
    function handleRestart() {
        setOpen(false);
        const toast: Toast = {title: "Service restarted", description: serviceName, level: "Info"} as Toast;
        serviceService.restartService(serviceName).then(() => toaster.bake(toast)).catch(toaster.catchGrpc)
            .finally(() => window.location.reload());
    }
    function handleReload() {
        setOpen(false);
        reloadWebServer.mutateAsync({name: serviceName})
            .then(() => toaster.bake({title: "WebServer reloaded", description: serviceName, level: "Info"} as Toast))
            .catch((e: Error) => OpenDialog(<WebServerReloadErrorDialog serviceName={serviceName} output={e.message} onClose={CloseDialog}/>));
    }
    return <div className={cls.ServiceLifecycleActionsContainer} ref={container}>
        <div className={cls.SplitButton}>
            <Button onClick={handleRestart} disabled={isInFlight}>Restart</Button>
            <Button onClick={toggleMenu} disabled={isInFlight} ariaLabel="Service actions">▾</Button>
        </div>
        {open && createPortal(<div ref={menu} className={cls.Menu} style={position}>
            <Button onClick={running ? handleStop : handleRestart} disabled={isInFlight}>{running ? "Stop" : "Start"}</Button>
            {isWebServer && <Button onClick={handleReload} disabled={isInFlight || reloadWebServer.isPending || !running}>Reload</Button>}
        </div>, document.body)}
    </div>;
}
