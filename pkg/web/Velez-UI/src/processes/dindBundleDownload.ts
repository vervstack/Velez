import {dindsService} from "@/processes/api/dinds.ts"

export function buildDockerHostLine(host: string, port?: number): string {
    return `DOCKER_HOST=tcp://${host}:${port || 2375} DOCKER_TLS_VERIFY=1 DOCKER_CERT_PATH=<cert-dir>`
}

function downloadFile(filename: string, content: string, type: string) {
    const url = URL.createObjectURL(new Blob([content], {type}))
    const anchor = document.createElement("a")
    anchor.href = url
    anchor.download = filename
    anchor.click()
    setTimeout(() => URL.revokeObjectURL(url), 1000)
}

export async function downloadDindBundle(name: string, environment: string | undefined, port?: number) {
    const bundle = await dindsService.getDindClientBundle({name, environment})
    if (!bundle.caPem || !bundle.certPem || !bundle.keyPem) throw new Error("Incomplete client certificate bundle.")
    downloadFile("ca.pem", bundle.caPem, "application/x-pem-file")
    downloadFile("cert.pem", bundle.certPem, "application/x-pem-file")
    downloadFile("key.pem", bundle.keyPem, "application/x-pem-file")
    downloadFile("README.txt", `${buildDockerHostLine(window.location.hostname, port)}\n`, "text/plain")
}
