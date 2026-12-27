export type CertificateMode = "http" | "domain" | "wildcard"
export type ProxyMode = "reverse" | "subdomain"

export interface ProxyConfig {
    domain: string
    mode: ProxyMode
    targets: string[]
    upstreamName: string
    certificate: CertificateMode
    certificateName: string
}

export function validDomain(value: string): boolean {
    return value.length <= 253 && value.includes(".") && value.split(".").every(label =>
        label.length > 0 && label.length <= 63 && /^[a-zA-Z0-9](?:[a-zA-Z0-9-]*[a-zA-Z0-9])?$/.test(label))
}

export function validTarget(value: string): boolean {
    const match = /^([a-zA-Z0-9](?:[a-zA-Z0-9.-]*[a-zA-Z0-9])?):([0-9]{1,5})$/.exec(value)
    if (!match) return false
    const host = match[1]
    return host.split(".").every(label => label.length > 0 && label.length <= 63 &&
        /^[a-zA-Z0-9](?:[a-zA-Z0-9-]*[a-zA-Z0-9])?$/.test(label)) && Number(match[2]) > 0 && Number(match[2]) <= 65535
}

export function upstreamFromDomain(domain: string): string {
    return (domain.split(".")[0] ?? "").replace(/[^a-zA-Z0-9_-]/g, "")
}

export function certificateFromDomain(domain: string, mode: CertificateMode): string {
    if (mode !== "wildcard") return domain
    if (domain.startsWith("*.")) return domain.slice(2)
    const labels = domain.split(".")
    return labels.length > 2 ? labels.slice(1).join(".") : domain
}

export function siteFileName(domain: string): string {
    return `${domain.toLowerCase().replace(/\./g, "-")}.conf`
}

export function dindNetworks(targets: string[], names: string[]): string[] {
    const known = new Set(names)
    return [...new Set(targets.map(target => target.split(":")[0])
        .filter(name => known.has(name)).map(name => `${name}-net`))]
}

export function buildConfig(config: ProxyConfig): string {
    if (!validDomain(config.domain)) throw new Error("Enter a valid domain without a wildcard.")
    if (!config.targets.length || config.targets.some(target => !validTarget(target))) {
        throw new Error("Enter valid host:port targets.")
    }
    if (config.mode === "reverse" && config.targets.length !== 1) throw new Error("Enter one target.")
    if (config.mode === "subdomain" && !/^[a-zA-Z0-9_-]+$/.test(config.upstreamName)) {
        throw new Error("Enter a valid upstream name.")
    }
    if (config.certificate !== "http" && !/^[a-zA-Z0-9][a-zA-Z0-9._-]*$/.test(config.certificateName)) {
        throw new Error("Enter a valid certificate directory name.")
    }
    const servers = config.targets.map(target => `    server ${target};`).join("\n")
    const upstream = config.mode === "subdomain"
        ? `upstream ${config.upstreamName} {\n${servers}\n}\n\n`
        : ""
    const tls = config.certificate === "http" ? "" :
        `    listen 443 ssl;\n    ssl_certificate /etc/letsencrypt/live/${config.certificateName}/fullchain.pem;\n` +
        `    ssl_certificate_key /etc/letsencrypt/live/${config.certificateName}/privkey.pem;\n`
    const target = config.mode === "subdomain" ? config.upstreamName : config.targets[0]
    return `${upstream}server {\n    listen 80;\n${tls}    server_name ${config.domain};\n\n    location / {\n        proxy_pass http://${target};\n        proxy_set_header Host $host;\n        proxy_set_header X-Real-IP $remote_addr;\n        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;\n        proxy_set_header X-Forwarded-Proto $scheme;\n    }\n}\n`
}
