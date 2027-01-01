import {VervPluginType, VervPluginState} from "@/app/api/velez"

import MatreshkaIcon from "@/assets/icons/services/matreshka.png";
import MakoshIcon from "@/assets/icons/services/makosh.png";
import PortainerIcon from "@/assets/icons/services/portainer.svg";
import HeadscaleIcon from "@/assets/icons/services/headscale.svg";
import AngieIcon from "@/assets/icons/services/angie.png";
import DatabasePixelIcon from "@/assets/icons/services/database-pixel.svg";
import AutoUpdateIcon from "@/assets/icons/services/auto-update.svg";
import GrafanaPluginIcon from "@/assets/icons/services/grafana.svg";

import UnknownServiceIcon from "@/assets/icons/unknown.svg";

export class VervPlugin {
    title: string
    icon: string
    serviceName: string

    description: string
    type: VervPluginType

    state: VervPluginState = VervPluginState.unknown

    nodeIds: string[] = []
    masterNodeId?: string

    constructor(type: VervPluginType, serviceName: string) {
        const serviceMeta = metaByType.get(type);
        this.type = type;
        this.serviceName = serviceName;

        if (!serviceMeta) {
            this.title = type.toString()
            this.icon = UnknownServiceIcon
            this.description = `Unknown service. If only we knew what it is, but we don't know what it is`
            return
        }

        this.title = serviceMeta.title;
        this.icon = serviceMeta.icon;
        this.description = serviceMeta.description;

    }
}

interface ServiceMeta {
    title: string
    icon: string
    description: string
}

const metaByType = new Map<VervPluginType, ServiceMeta>();
metaByType.set(VervPluginType.makosh, {
    title: "Makosh",
    icon: MakoshIcon,
    description: `Verv's Standard service discovery inside cluster`
});
metaByType.set(VervPluginType.matreshka, {
    title: "Matreshka",
    icon: MatreshkaIcon,
    description: `Verv's Standard configuration system`
});
metaByType.set(VervPluginType.portainer, {
    title: "Portainer",
    icon: PortainerIcon,
    description: `Docker engine web interface`
});
metaByType.set(VervPluginType.headscale, {
    title: "Headscale",
    icon: HeadscaleIcon,
    description: `Verv's default private network manager.`
})

metaByType.set(VervPluginType.webserver, {
    title: "Angie (WebServer)",
    icon: AngieIcon,
    description: `Cluster entrypoint`
});

metaByType.set(VervPluginType.statefull_pg, {
    title: "Stateful mode (Postgres)",
    icon: DatabasePixelIcon,
    description: `
    Deployed Postgres DB that stores information about services and
    allows multiple Velez nodes assemble into cluster.
    The Verv API remains operational even if the state is unavailable, avoiding a single point of failure.`
});

metaByType.set(VervPluginType.auto_update, {
    title: "Auto-update",
    icon: AutoUpdateIcon,
    description: `Keeps Velez app services on the newest version`
});

metaByType.set(VervPluginType.grafana, {
    title: "Grafana",
    icon: GrafanaPluginIcon,
    description: "Observability: Grafana link, dashboard URL templates and Alloy log collection"
});

// VervPluginType.registry is superseded by the dedicated Container Registry page
// (src/pages/container-registry/) — intentionally no metaByType entry here.

export function getLinkToPort(port: number): string {
    const {protocol, hostname} = window.location;
    return `${protocol}//${hostname}:${port}`;
}

