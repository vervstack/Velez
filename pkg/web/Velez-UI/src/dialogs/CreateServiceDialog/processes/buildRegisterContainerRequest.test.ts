import {describe, expect, it} from "vitest"

import {PortProtocol, RunnerProvider, RunnerScope} from "@/app/api/velez"
import {
    buildRegisterContainerRequest,
    RegisterContainerForm,
    RunnerForm,
} from "@/dialogs/CreateServiceDialog/processes/buildRegisterContainerRequest.ts"

const PORT = {servicePortNumber: 5432, exposedTo: 15432, protocol: PortProtocol.tcp}

function newForm(overrides: Partial<RegisterContainerForm> = {}): RegisterContainerForm {
    return {
        containerId: "abc",
        environment: "",
        serviceName: " app ",
        pattern: "generic",
        links: [{source: "/srv/a", destination: "/data", volumeName: " app_data ", isKeptAsBind: false}],
        isClusterMode: false,
        isKeepingPorts: false,
        ports: [],
        ...overrides,
    }
}

describe("buildRegisterContainerRequest", () => {
    it("carries the image tag only when one is given", () => {
        expect(buildRegisterContainerRequest(newForm({imageTag: "1.27.2"}))?.imageTag).toBe("1.27.2")
        expect(buildRegisterContainerRequest(newForm())).not.toHaveProperty("imageTag")
        expect(buildRegisterContainerRequest(newForm({imageName: " apache/couchdb "}))?.imageName)
            .toBe("apache/couchdb")
        expect(buildRegisterContainerRequest(newForm({imageName: "  "}))).toBeNull()
    })

    it("builds a generic request with trimmed names and links", () => {
        const req = buildRegisterContainerRequest(newForm())

        expect(req).toEqual({
            containerId: "abc",
            environment: "",
            serviceName: "app",
            bindMountLinks: [{source: "/srv/a", volumeName: "app_data"}],
            keepPortMapping: false,
            ports: [],
            generic: {},
        })
    })

    it("builds a postgres request without a login when the env already has it", () => {
        const req = buildRegisterContainerRequest(newForm({pattern: "postgres"}))

        expect(req?.pg).toEqual({})
        expect(req?.generic).toBeUndefined()
    })

    it("carries the asked login in the pg pattern", () => {
        const req = buildRegisterContainerRequest(newForm({
            pattern: "postgres",
            pgLogin: {superuser: " admin ", password: "secret"},
        }))

        expect(req?.pg).toEqual({superuser: "admin", password: "secret"})
    })

    it("refuses a postgres request whose asked login is incomplete", () => {
        const req = buildRegisterContainerRequest(newForm({
            pattern: "postgres",
            pgLogin: {superuser: "admin", password: ""},
        }))

        expect(req).toBeNull()
    })

    it("builds an empty registry pattern when the container has no auth", () => {
        const req = buildRegisterContainerRequest(newForm({pattern: "registry"}))

        expect(req?.registry).toEqual({})
        expect(req?.generic).toBeUndefined()
    })

    it("carries the asked login in the registry pattern", () => {
        const req = buildRegisterContainerRequest(newForm({
            pattern: "registry",
            registryLogin: {username: " ci ", password: "secret"},
        }))

        expect(req?.registry).toEqual({username: "ci", password: "secret"})
    })

    it("refuses a registry request whose asked login is incomplete", () => {
        expect(buildRegisterContainerRequest(newForm({
            pattern: "registry",
            registryLogin: {username: "ci", password: ""},
        }))).toBeNull()
        expect(buildRegisterContainerRequest(newForm({
            pattern: "registry",
            registryLogin: {username: " ", password: "secret"},
        }))).toBeNull()
    })

    it("sends the listed ports when the mapping is not kept", () => {
        const req = buildRegisterContainerRequest(newForm({ports: [PORT]}))

        expect(req?.keepPortMapping).toBe(false)
        expect(req?.ports).toEqual([PORT])
    })

    it("keeps the mapping with no listed ports", () => {
        const req = buildRegisterContainerRequest(newForm({isKeepingPorts: true}))

        expect(req?.keepPortMapping).toBe(true)
        expect(req?.ports).toEqual([])
    })

    it("refuses keeping the mapping together with listed ports", () => {
        expect(buildRegisterContainerRequest(newForm({isKeepingPorts: true, ports: [PORT]}))).toBeNull()
    })

    it("omits the port fields in cluster mode", () => {
        const req = buildRegisterContainerRequest(newForm({isClusterMode: true, ports: [PORT]}))

        expect(req).not.toBeNull()
        expect(req).not.toHaveProperty("keepPortMapping")
        expect(req).not.toHaveProperty("ports")
    })

    it("refuses an empty service name, container id or link volume name", () => {
        expect(buildRegisterContainerRequest(newForm({serviceName: "  "}))).toBeNull()
        expect(buildRegisterContainerRequest(newForm({containerId: ""}))).toBeNull()
        expect(buildRegisterContainerRequest(newForm({
            links: [{source: "/srv/a", destination: "/data", volumeName: " ", isKeptAsBind: false}],
        }))).toBeNull()
    })
})

describe("buildRegisterContainerRequest kept bind mounts and elevated access", () => {
    const keptLink = {source: "/var/run/docker.sock", destination: "/docker.sock", volumeName: " ", isKeptAsBind: true}

    it("sends a kept link without a volume name and does not need one", () => {
        const req = buildRegisterContainerRequest(newForm({links: [keptLink]}))

        expect(req?.bindMountLinks).toEqual([{source: "/var/run/docker.sock", isKeptAsBind: true}])
    })

    it("sets the elevated access flag only when it is allowed", () => {
        expect(buildRegisterContainerRequest(newForm({isElevatedAccessAllowed: true}))?.isElevatedAccessAllowed)
            .toBe(true)
        expect(buildRegisterContainerRequest(newForm({isElevatedAccessAllowed: false})))
            .not.toHaveProperty("isElevatedAccessAllowed")
        expect(buildRegisterContainerRequest(newForm())).not.toHaveProperty("isElevatedAccessAllowed")
    })

    it("carries the elevated access flag and kept links through a role change in cluster mode", () => {
        const req = buildRegisterContainerRequest(newForm({
            rootContainerId: "b",
            isClusterMode: true,
            isElevatedAccessAllowed: true,
            links: [keptLink],
        }))

        expect(req?.isElevatedAccessAllowed).toBe(true)
        expect(req?.bindMountLinks).toEqual([{source: "/var/run/docker.sock", isKeptAsBind: true}])
    })
})

describe("buildRegisterContainerRequest role change", () => {
    it("sends the role ids with kept ports and the service pattern's settings", () => {
        const req = buildRegisterContainerRequest(newForm({
            rootContainerId: "b",
            serviceContainerId: "c",
            pattern: "postgres",
            pgLogin: {superuser: "postgres", password: "pw"},
            links: [],
            isKeepingPorts: true,
            ports: [],
            imageTag: "16.2",
        }))

        expect(req).toMatchObject({
            containerId: "abc",
            rootContainerId: "b",
            serviceContainerId: "c",
            keepPortMapping: true,
            ports: [],
            imageTag: "16.2",
            pg: {superuser: "postgres", password: "pw"},
        })
        expect(req).not.toHaveProperty("generic")
    })

    it("sends only the service id when the root is kept", () => {
        const req = buildRegisterContainerRequest(newForm({serviceContainerId: "c"}))

        expect(req).toHaveProperty("serviceContainerId", "c")
        expect(req).not.toHaveProperty("rootContainerId")
    })

    it("keeps a couchdb pattern on a role change", () => {
        const req = buildRegisterContainerRequest(newForm({
            rootContainerId: "b",
            pattern: "couchdb",
            couchdbLogin: {username: "admin", password: "secret"},
            links: [],
            isKeepingPorts: true,
        }))

        expect(req?.couchdb?.instanceName).toBe("app")
        expect(req?.serviceName).toBe("couchdb_app")
    })

    it("still validates blank volume names and service name", () => {
        const links = [{source: "/srv/a", destination: "/data", volumeName: " ", isKeptAsBind: false}]

        expect(buildRegisterContainerRequest(newForm({rootContainerId: "b", links}))).toBeNull()
        expect(buildRegisterContainerRequest(newForm({rootContainerId: "b", serviceName: " "}))).toBeNull()
    })

    it("sends trimmed links in cluster mode", () => {
        const req = buildRegisterContainerRequest(newForm({rootContainerId: "b", isClusterMode: true}))

        expect(req?.bindMountLinks).toEqual([{source: "/srv/a", volumeName: "app_data"}])
    })

    it("needs every link named in cluster mode", () => {
        const links = [{source: "/srv/a", destination: "/data", volumeName: " ", isKeptAsBind: false}]

        expect(buildRegisterContainerRequest(newForm({rootContainerId: "b", isClusterMode: true, links})))
            .toBeNull()
    })

    it("sends no role ids when roles are untouched", () => {
        const req = buildRegisterContainerRequest(newForm())

        expect(req).not.toHaveProperty("rootContainerId")
        expect(req).not.toHaveProperty("serviceContainerId")
    })
})

describe("buildRegisterContainerRequest runner pattern", () => {
    const githubRunner: RunnerForm = {
        provider: RunnerProvider.GITHUB,
        scope: RunnerScope.REPO,
        target: " acme/app ",
        baseUrl: "https://ignored.example",
        labels: " a, ,b ",
        dockerImage: "ignored",
        concurrent: "nope",
        accessToken: " ",
        registrationToken: "",
    }

    it("builds a github runner pattern omitting blank optionals and gitlab-only fields", () => {
        const req = buildRegisterContainerRequest(newForm({pattern: "runner", runner: githubRunner}))

        expect(req?.runner).toEqual({
            provider: RunnerProvider.GITHUB,
            scope: RunnerScope.REPO,
            target: "acme/app",
            labels: ["a", "b"],
            baseUrl: undefined,
            dockerImage: undefined,
            concurrent: undefined,
            accessToken: undefined,
            registrationToken: undefined,
        })
    })

    it("builds a gitlab runner pattern with its own fields and tokens", () => {
        const req = buildRegisterContainerRequest(newForm({
            pattern: "runner",
            runner: {
                ...githubRunner,
                provider: RunnerProvider.GITLAB,
                baseUrl: " https://gitlab.example ",
                dockerImage: " alpine ",
                concurrent: " 3 ",
                accessToken: " pat ",
                registrationToken: " glrt ",
            },
        }))

        expect(req?.runner).toMatchObject({
            baseUrl: "https://gitlab.example",
            dockerImage: "alpine",
            concurrent: 3,
            accessToken: "pat",
            registrationToken: "glrt",
        })
    })

    it("refuses a runner without target, provider or a valid gitlab concurrency", () => {
        const build = (runner: RunnerForm) => buildRegisterContainerRequest(newForm({pattern: "runner", runner}))

        expect(build({...githubRunner, target: " "})).toBeNull()
        expect(build({...githubRunner, provider: undefined})).toBeNull()
        expect(build({...githubRunner, provider: RunnerProvider.GITLAB, concurrent: "0"})).toBeNull()
        expect(buildRegisterContainerRequest(newForm({pattern: "runner"}))).toBeNull()
    })

    it("builds a couchdb request with prefixed service name, credentials and bind-mount links", () => {
        const req = buildRegisterContainerRequest(newForm({
            pattern: "couchdb",
            serviceName: "obsidian-couchdb",
            couchdbLogin: {username: " admin ", password: "secret"},
        }))

        expect(req?.serviceName).toBe("couchdb_obsidian-couchdb")
        expect(req?.couchdb).toEqual({
            instanceName: "obsidian-couchdb",
            adminUsername: "admin",
            adminPassword: "secret",
        })
        expect(req?.generic).toBeUndefined()
        expect(req?.bindMountLinks).toEqual([{source: "/srv/a", volumeName: "app_data"}])
    })

    it("rejects a couchdb request whose bare instance name is invalid", () => {
        expect(buildRegisterContainerRequest(newForm({
            pattern: "couchdb", serviceName: "couchdb_",
        }))).toBeNull()
        expect(buildRegisterContainerRequest(newForm({
            pattern: "couchdb", serviceName: "Bad Name",
        }))).toBeNull()
    })

    it("builds a clickhouse pattern with prefixed service name and credentials", () => {
        const req = buildRegisterContainerRequest(newForm({
            pattern: "clickhouse",
            serviceName: " clickhouse_analytics ",
            clickhouseLogin: {username: " chadmin ", password: "chpw"},
        }))
        expect(req?.serviceName).toBe("clickhouse_analytics")
        expect(req?.clickhouse).toEqual({instanceName: "analytics", adminUsername: "chadmin", adminPassword: "chpw"})
        expect(buildRegisterContainerRequest(newForm({pattern: "clickhouse", serviceName: "Bad Name"}))).toBeNull()
    })

    it("builds a redis pattern with prefixed service name and optional password", () => {
        const noPw = buildRegisterContainerRequest(newForm({pattern: "redis", serviceName: " cache "}))
        expect(noPw?.serviceName).toBe("redis_cache")
        expect(noPw?.redis).toEqual({instanceName: "cache"})

        const withPw = buildRegisterContainerRequest(newForm({
            pattern: "redis", serviceName: "redis_cache", redisPassword: "secret",
        }))
        expect(withPw?.serviceName).toBe("redis_cache")
        expect(withPw?.redis).toEqual({instanceName: "cache", adminPassword: "secret"})
    })

    it("rejects invalid redis bare names", () => {
        expect(buildRegisterContainerRequest(newForm({pattern: "redis", serviceName: "redis_"}))).toBeNull()
        expect(buildRegisterContainerRequest(newForm({pattern: "redis", serviceName: "Bad Name"}))).toBeNull()
    })
})
