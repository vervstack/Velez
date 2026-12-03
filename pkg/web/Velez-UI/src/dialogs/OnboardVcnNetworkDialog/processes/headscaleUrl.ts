import type {DockerContainer} from "@/app/api/velez"

const HEADSCALE_HTTP_PORT = 8080
const ALTERNATE_HEADSCALE_HTTP_PORT = 8081
const SINGLE_NODE_NAME = "VelezSingleNode"

export function suggestHeadscaleUrl(
    container: DockerContainer, nodeName: string | undefined, pageHost: string,
): string {
    const publishedPorts = container.ports?.filter(function isPublishedHttpPort(port) {
        return Boolean(port.exposedTo) && port.protocol !== "udp"
    })
    for (const servicePort of [HEADSCALE_HTTP_PORT, ALTERNATE_HEADSCALE_HTTP_PORT]) {
        const port = publishedPorts?.find((port) => port.servicePortNumber === servicePort)
        if (port) {
            const host = nodeName && nodeName !== SINGLE_NODE_NAME ? nodeName : pageHost
            return `http://${host}:${port.exposedTo}`
        }
    }

    return ""
}
