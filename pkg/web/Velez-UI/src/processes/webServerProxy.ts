import {queryClient} from "@/app/queryClient.ts"
import {networksService} from "@/processes/api/networks.ts"
import {webServerService} from "@/processes/api/webserver.ts"
import {CONTAINERS_QUERY_KEY} from "@/processes/queries/containers.ts"
import {NETWORKS_QUERY_KEY} from "@/processes/queries/networks.ts"
import {WEB_SERVERS_QUERY_KEY} from "@/processes/queries/webserver.ts"

export class WebServerProxyError extends Error {
    constructor(message: string, public readonly enabled: boolean) {
        super(message)
    }
}

export async function applyWebServerProxySite(name: string, fileName: string, content: string) {
    let created = false
    let enabled = false
    try {
        await webServerService.createSite({name, fileName, content})
        created = true
        await webServerService.setSiteEnabled({name, fileName, isEnabled: true})
        enabled = true
        await webServerService.reloadWebServer({name})
    } catch (error) {
        let message = (error as Error).message
        if (enabled) {
            try {
                await webServerService.setSiteEnabled({name, fileName, isEnabled: false})
                message += `\nSite ${fileName} was left disabled. Edit it in Configs before enabling.`
            } catch (rollbackError) {
                message += `\nCould not disable the site: ${(rollbackError as Error).message}. Disable it in Configs.`
            }
        } else if (created) {
            message += ` Site ${fileName} was created disabled; use Configs to edit or enable it.`
        }
        throw new WebServerProxyError(message, enabled)
    } finally {
        void queryClient.invalidateQueries({queryKey: [...WEB_SERVERS_QUERY_KEY, name, "configs"]})
    }
}

interface ProxyNetwork {
    id?: string
    members?: {containerId?: string, containerName?: string}[]
}

export async function connectProxyNetworks(
    networks: (ProxyNetwork | undefined)[], containerName: string, containerId: string | undefined, environment: string,
) {
    for (const network of networks) {
        if (!network?.members?.some(member => (Boolean(member.containerId) && member.containerId === containerId) ||
            member.containerName?.replace(/^\//, "") === containerName.replace(/^\//, ""))) {
            await networksService.connectContainer({networkId: network?.id, containerName, environment})
            void queryClient.invalidateQueries({queryKey: NETWORKS_QUERY_KEY})
            void queryClient.invalidateQueries({queryKey: ["services"]})
            void queryClient.invalidateQueries({queryKey: CONTAINERS_QUERY_KEY})
        }
    }
}

export async function createWebServerProxy(
    name: string, fileName: string, content: string, networks: (ProxyNetwork | undefined)[],
    containerName: string, containerId: string | undefined, environment: string,
) {
    await connectProxyNetworks(networks, containerName, containerId, environment)
    await applyWebServerProxySite(name, fileName, content)
}
