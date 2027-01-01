import {
    RunnerProvider,
    type Port,
    type RegisterContainerRequest,
    type RegisterContainerRequestRunnerPattern,
    type RunnerScope,
} from "@/app/api/velez"
import {parseConcurrent} from "@/processes/parseConcurrent.ts"
import {validateInstanceName} from "@/processes/mappings/instanceName.ts"
import {ResolvedLink} from "@/dialogs/CreateServiceDialog/processes/bindMounts.ts"

export type RegisterPattern = "generic" | "postgres" | "couchdb" | "clickhouse" | "registry" | "runner" | "redis"

export interface PgLogin {
    superuser: string
    password: string
}

export interface CouchdbLogin {
    username: string
    password: string
}

export interface ClickhouseLogin {
    username: string
    password: string
}

export interface RegistryLogin {
    username: string
    password: string
}

export interface RunnerForm {
    provider?: RunnerProvider
    scope: RunnerScope
    target: string
    baseUrl: string
    labels: string
    dockerImage: string
    concurrent: string
    accessToken: string
    registrationToken: string
}

export interface RegisterContainerForm {
    containerId: string
    environment: string
    serviceName: string
    pattern: RegisterPattern
    pgLogin?: PgLogin
    couchdbLogin?: CouchdbLogin
    clickhouseLogin?: ClickhouseLogin
    redisPassword?: string
    registryLogin?: RegistryLogin
    runner?: RunnerForm
    links: ResolvedLink[]
    isClusterMode: boolean
    isKeepingPorts: boolean
    ports: Port[]
    imageName?: string
    imageTag?: string
    rootContainerId?: string
    serviceContainerId?: string
    replaceRootPorts?: boolean
    isElevatedAccessAllowed?: boolean
}

function isPgLoginIncomplete(form: RegisterContainerForm): boolean {
    if (form.pattern !== "postgres" || !form.pgLogin) return false
    return !form.pgLogin.superuser.trim() || !form.pgLogin.password
}

function couchdbBareInstanceName(serviceName: string): string {
    return serviceName.trim().replace(/^couchdb_/i, "")
}

function isCouchdbInvalid(form: RegisterContainerForm): boolean {
    if (form.pattern !== "couchdb") return false
    const bare = couchdbBareInstanceName(form.serviceName)
    return !bare || validateInstanceName(bare) !== undefined
}

function isClickhouseInvalid(form: RegisterContainerForm): boolean {
    if (form.pattern !== "clickhouse") return false
    const bare = form.serviceName.trim().replace(/^clickhouse_/i, "")
    return !bare || validateInstanceName(bare) !== undefined
}

function redisBareInstanceName(serviceName: string): string {
    return serviceName.trim().replace(/^redis_/i, "")
}

function isRedisInvalid(form: RegisterContainerForm): boolean {
    if (form.pattern !== "redis") return false
    const bare = redisBareInstanceName(form.serviceName)
    return !bare || validateInstanceName(bare) !== undefined
}

function isRegistryLoginIncomplete(form: RegisterContainerForm): boolean {
    if (form.pattern !== "registry" || !form.registryLogin) return false
    return !form.registryLogin.username.trim() || !form.registryLogin.password
}

function isGitlab(runner: RunnerForm): boolean {
    return runner.provider === RunnerProvider.GITLAB
}

function isRunnerInvalid(form: RegisterContainerForm): boolean {
    if (form.pattern !== "runner") return false
    const runner = form.runner
    if (!runner || !runner.provider || !runner.target.trim()) return true
    if (!isGitlab(runner) || !runner.concurrent.trim()) return false
    return parseConcurrent(runner.concurrent) === undefined
}

function buildRunnerPattern(runner: RunnerForm): RegisterContainerRequestRunnerPattern {
    const gitlab = isGitlab(runner)
    return {
        provider: runner.provider,
        scope: runner.scope,
        target: runner.target.trim(),
        labels: runner.labels.split(",").map((label) => label.trim()).filter((label) => label.length > 0),
        baseUrl: gitlab ? runner.baseUrl.trim() || undefined : undefined,
        dockerImage: gitlab ? runner.dockerImage.trim() || undefined : undefined,
        concurrent: gitlab ? parseConcurrent(runner.concurrent) : undefined,
        accessToken: runner.accessToken.trim() || undefined,
        registrationToken: runner.registrationToken.trim() || undefined,
    }
}

function hasBlankLinkName(form: RegisterContainerForm): boolean {
    return form.links.some((link) => !link.isKeptAsBind && !link.volumeName.trim())
}

function bindMountLinksOf(form: RegisterContainerForm) {
    return form.links.map((link) => ({
        source: link.source,
        ...(link.isKeptAsBind ? {isKeptAsBind: true} : {volumeName: link.volumeName.trim()}),
        ...(link.containerId ? {containerId: link.containerId} : {}),
    }))
}

function elevatedAccessFieldOf(form: RegisterContainerForm) {
    return form.isElevatedAccessAllowed ? {isElevatedAccessAllowed: true} : {}
}

function isInvalid(form: RegisterContainerForm): boolean {
    if (!form.containerId || !form.serviceName.trim()) return true
    if (form.imageName !== undefined && !form.imageName.trim()) return true
    if (hasBlankLinkName(form)) return true
    if (isPgLoginIncomplete(form)) return true
    if (isRegistryLoginIncomplete(form)) return true
    if (isRunnerInvalid(form)) return true
    if (isCouchdbInvalid(form)) return true
    if (isClickhouseInvalid(form)) return true
    if (isRedisInvalid(form)) return true
    return !form.isClusterMode && form.isKeepingPorts && form.ports.length > 0
}

export function buildRegisterContainerRequest(form: RegisterContainerForm): RegisterContainerRequest | null {
    if (isInvalid(form)) return null

    const base = {
        containerId: form.containerId,
        environment: "",
        serviceName: form.serviceName.trim(),
        ...(form.rootContainerId ? {rootContainerId: form.rootContainerId} : {}),
        ...(form.serviceContainerId ? {serviceContainerId: form.serviceContainerId} : {}),
        ...(form.replaceRootPorts ? {replaceRootPorts: true} : {}),
        ...(form.imageName ? {imageName: form.imageName.trim()} : {}),
        ...(form.imageTag === undefined ? {} : {imageTag: form.imageTag}),
        bindMountLinks: bindMountLinksOf(form),
        ...elevatedAccessFieldOf(form),
        ...(form.isClusterMode ? {} : {
            keepPortMapping: form.isKeepingPorts,
            ports: form.isKeepingPorts ? [] : form.ports,
        }),
    }

    if (form.pattern === "generic") return {...base, generic: {}}

    if (form.pattern === "couchdb") {
        const bareName = couchdbBareInstanceName(form.serviceName)
        const login = form.couchdbLogin
        const prefixedName = `couchdb_${bareName}`
        return {
            ...base,
            serviceName: prefixedName,
            couchdb: {
                instanceName: bareName,
                ...(login?.username.trim() ? {adminUsername: login.username.trim()} : {}),
                ...(login?.password ? {adminPassword: login.password} : {}),
            },
        }
    }

    if (form.pattern === "clickhouse") {
        const bareName = form.serviceName.trim().replace(/^clickhouse_/i, "")
        const login = form.clickhouseLogin
        return {
            ...base,
            serviceName: `clickhouse_${bareName}`,
            clickhouse: {
                instanceName: bareName,
                ...(login?.username.trim() ? {adminUsername: login.username.trim()} : {}),
                ...(login?.password ? {adminPassword: login.password} : {}),
            },
        }
    }

    if (form.pattern === "redis") {
        const bareName = redisBareInstanceName(form.serviceName)
        return {
            ...base,
            serviceName: `redis_${bareName}`,
            redis: {
                instanceName: bareName,
                ...(form.redisPassword ? {adminPassword: form.redisPassword} : {}),
            },
        }
    }

    if (form.pattern === "runner") return form.runner ? {...base, runner: buildRunnerPattern(form.runner)} : null

    if (form.pattern === "registry") {
        const registry = form.registryLogin
            ? {username: form.registryLogin.username.trim(), password: form.registryLogin.password}
            : {}
        return {...base, registry}
    }

    const pg = form.pgLogin ? {superuser: form.pgLogin.superuser.trim(), password: form.pgLogin.password} : {}
    return {...base, pg}
}
