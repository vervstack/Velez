import type {DockerContainer} from "@/app/api/velez"

export function isTailscaleSidecar(container: DockerContainer | undefined): boolean {
    return Boolean(container?.networkOwnerContainerId) &&
        (container?.imageName ?? "").toLowerCase().includes("tailscale")
}
