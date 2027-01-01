import {ComponentType} from "react"

import {RunnerProvider, ServicePattern} from "@/app/api/velez"
import type {RegisterPattern} from "@/dialogs/CreateServiceDialog/processes/buildRegisterContainerRequest.ts"
import DindIcon from "@/components/base/icons/DindIcon.tsx"
import GithubIcon from "@/components/base/icons/GithubIcon.tsx"
import GitlabIcon from "@/components/base/icons/GitlabIcon.tsx"
import PostgresIcon from "@/components/base/icons/PostgresIcon.tsx"
import RegistryIcon from "@/components/base/icons/RegistryIcon.tsx"
import S3Icon from "@/components/base/icons/S3Icon.tsx"
import ServiceIcon from "@/components/base/icons/ServiceIcon.tsx"
import CouchdbIcon from "@/components/base/icons/CouchdbIcon.tsx"
import ClickhouseIcon from "@/components/base/icons/ClickhouseIcon.tsx"
import RedisIcon from "@/components/base/icons/RedisIcon.tsx"
import WebServerIcon from "@/components/base/icons/WebServerIcon.tsx"
import GrafanaIcon from "@/components/base/icons/GrafanaIcon.tsx"
import LokiIcon from "@/components/base/icons/LokiIcon.tsx"
import VictoriaMetricsIcon from "@/components/base/icons/VictoriaMetricsIcon.tsx"
import TempoIcon from "@/components/base/icons/TempoIcon.tsx"

export type ServiceScreen = "picker" | "generic" | "postgres" | "registry" | "s3" | "dind"
    | "githubRunner" | "gitlabRunner" | "webServer" | "couchdb" | "clickhouse" | "redis" | "grafana" | "loki" | "victoriaMetrics" | "tempo"

export type ProductScreen = Exclude<ServiceScreen, "picker">

export interface ProductCard {
    screen: ProductScreen
    title: string
    description: string
    icon: ComponentType<{className?: string}>
}

export const PRODUCT_CARDS: ProductCard[] = [
    {
        screen: "generic",
        title: "Generic container/image",
        description: "Run any Docker image, optionally from Git",
        icon: ServiceIcon,
    },
    {screen: "couchdb", title: "CouchDB", description: "A managed CouchDB instance", icon: CouchdbIcon},
    {screen: "clickhouse", title: "ClickHouse", description: "A managed ClickHouse analytics node with embedded Keeper", icon: ClickhouseIcon},
    {
        screen: "redis",
        title: "Redis",
        description: "A managed Redis instance",
        icon: RedisIcon,
    },
    {screen: "grafana", title: "Grafana", description: "Managed Grafana with optional Loki, VictoriaMetrics, Tempo and Alloy", icon: GrafanaIcon},
    {screen: "loki", title: "Loki", description: "A managed Loki log storage instance", icon: LokiIcon},
    {screen: "victoriaMetrics", title: "VictoriaMetrics", description: "A managed VictoriaMetrics metrics storage instance", icon: VictoriaMetricsIcon},
    {screen: "tempo", title: "Tempo", description: "A managed Tempo distributed tracing backend", icon: TempoIcon},
    {screen: "postgres", title: "PostgreSQL", description: "A managed PostgreSQL database instance", icon: PostgresIcon},
    {
        screen: "registry",
        title: "Container registry",
        description: "A private registry to store your images",
        icon: RegistryIcon,
    },
    {screen: "s3", title: "S3 storage", description: "An S3-compatible object storage instance", icon: S3Icon},
    {screen: "webServer", title: "WebServer", description: "An nginx web server", icon: WebServerIcon},
    {
        screen: "dind",
        title: "Docker in Docker",
        description: "An isolated Docker daemon for builds and runners",
        icon: DindIcon,
    },
    {screen: "githubRunner", title: "GitHub runner", description: "A self-hosted GitHub Actions runner", icon: GithubIcon},
    {screen: "gitlabRunner", title: "GitLab runner", description: "A self-hosted GitLab CI runner", icon: GitlabIcon},
]

const SCREEN_TITLES: Record<ServiceScreen, string> = {
    picker: "Create service",
    generic: "Create app",
    postgres: "Create database",
    couchdb: "Create CouchDB",
    clickhouse: "Create ClickHouse",
    redis: "Create Redis",
    grafana: "Create Grafana",
    loki: "Create Loki",
    victoriaMetrics: "Create VictoriaMetrics",
    tempo: "Create Tempo",
    registry: "Create registry",
    s3: "Create S3 instance",
    dind: "Create Docker daemon",
    webServer: "Create WebServer",
    githubRunner: "Create runner",
    gitlabRunner: "Create runner",
}

export function screenTitle(screen: ServiceScreen): string {
    return SCREEN_TITLES[screen]
}

export function runnerProviderOf(screen: ServiceScreen): RunnerProvider | undefined {
    if (screen === "githubRunner") return RunnerProvider.GITHUB
    if (screen === "gitlabRunner") return RunnerProvider.GITLAB
    return undefined
}

export function registerPatternOf(screen: ServiceScreen): RegisterPattern {
    if (screen === "postgres") return "postgres"
    if (screen === "couchdb") return "couchdb"
    if (screen === "clickhouse") return "clickhouse"
    if (screen === "redis") return "redis"
    if (screen === "registry") return "registry"
    if (screen === "githubRunner" || screen === "gitlabRunner") return "runner"
    return "generic"
}

const DEFAULT_SERVICE_TYPE = "Generic container"

export function serviceTypeLabel(screen?: ServiceScreen): string {
    return PRODUCT_CARDS.find((card) => card.screen === screen)?.title ?? DEFAULT_SERVICE_TYPE
}

export const ADOPTABLE_SCREENS: ProductScreen[] = [
    "generic", "postgres", "couchdb", "clickhouse", "redis", "registry", "githubRunner", "gitlabRunner",
]

const SUGGESTED_SCREEN_BY_PATTERN: Partial<Record<ServicePattern, ServiceScreen>> = {
    [ServicePattern.SERVICE_PATTERN_POSTGRES]: "postgres",
    [ServicePattern.SERVICE_PATTERN_COUCHDB]: "couchdb",
    [ServicePattern.SERVICE_PATTERN_CLICKHOUSE]: "clickhouse",
    [ServicePattern.SERVICE_PATTERN_REDIS]: "redis",
    [ServicePattern.SERVICE_PATTERN_REGISTRY]: "registry",
    [ServicePattern.SERVICE_PATTERN_GITHUB_RUNNER]: "githubRunner",
    [ServicePattern.SERVICE_PATTERN_GITLAB_RUNNER]: "gitlabRunner",
}

export function suggestedScreenOf(pattern?: ServicePattern): ServiceScreen | undefined {
    if (!pattern) return undefined
    return SUGGESTED_SCREEN_BY_PATTERN[pattern]
}
