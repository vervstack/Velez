import {describe, expect, it} from "vitest"

import {
    buildConfig, certificateFromDomain, dindNetworks, siteFileName, upstreamFromDomain, validDomain, validTarget,
} from "@/dialogs/WebServerProxyDialog/processes/config.ts"
import type {ProxyConfig} from "@/dialogs/WebServerProxyDialog/processes/config.ts"

const base: ProxyConfig = {
    domain: "app.example.ru", mode: "reverse", targets: ["app:8080"], upstreamName: "app",
    certificate: "http", certificateName: "",
}

describe("proxy config", () => {
    it("builds an HTTP reverse proxy with forwarding headers", () => {
        const result = buildConfig(base)
        expect(result).toContain("server_name app.example.ru;")
        expect(result).toContain("proxy_pass http://app:8080;")
        expect(result).toContain("proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;")
        expect(result).not.toContain("ssl_certificate")
    })
    it("builds a round-robin upstream with a custom name", () => {
        const result = buildConfig({...base, mode: "subdomain", upstreamName: "custom_group",
            targets: ["a:80", "b:8080"]})
        expect(result).toContain("upstream custom_group {\n    server a:80;\n    server b:8080;\n}")
        expect(result).toContain("proxy_pass http://custom_group;")
        expect(result).not.toMatch(/least_conn|ip_hash/)
    })
    it("derives names and allows certificate directory overrides", () => {
        expect(upstreamFromDomain("app.dev.example.ru")).toBe("app")
        expect(certificateFromDomain("app.example.ru", "domain")).toBe("app.example.ru")
        expect(certificateFromDomain("app.example.ru", "wildcard")).toBe("example.ru")
        expect(certificateFromDomain("example.ru", "wildcard")).toBe("example.ru")
        expect(certificateFromDomain("*.example.ru", "wildcard")).toBe("example.ru")
        expect(siteFileName("App.Example.ru")).toBe("app-example-ru.conf")
        for (const certificate of ["domain", "wildcard"] as const) {
            const result = buildConfig({...base, certificate, certificateName: "example.ru"})
            expect(result).toContain("listen 443 ssl;")
            expect(result).toContain("/etc/letsencrypt/live/example.ru/fullchain.pem")
            expect(result).toContain("/etc/letsencrypt/live/example.ru/privkey.pem")
        }
    })
    it("rejects unsafe domains, targets, names and certificate paths", () => {
        for (const domain of ["*.example.ru", "a;return.example", "-x.example", "a..example"]) {
            expect(validDomain(domain)).toBe(false)
        }
        for (const target of ["host:0", "host:65536", "host:80;", "host:80\nserver evil", "http://host:80"]) {
            expect(validTarget(target)).toBe(false)
        }
        expect(() => buildConfig({...base, domain: "a;evil.example"})).toThrow()
        expect(() => buildConfig({...base, targets: ["host:80;evil"]})).toThrow()
        expect(() => buildConfig({...base, mode: "subdomain", upstreamName: "a;evil"})).toThrow()
        expect(() => buildConfig({...base, certificate: "domain", certificateName: "../evil"})).toThrow()
        expect(() => buildConfig({...base, targets: []})).toThrow()
    })
    it("collects each referenced DinD network once, including manual targets", () => {
        expect(dindNetworks(["dind:80", "other:81", "dind:82", "normal:80"], ["dind", "other"]))
            .toEqual(["dind-net", "other-net"])
    })
})
