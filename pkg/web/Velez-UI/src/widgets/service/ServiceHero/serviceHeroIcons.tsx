import type {ComponentType} from "react"

import type {ProductScreen} from "@/dialogs/CreateServiceDialog/processes/serviceScreen.ts"
import CloudflareIcon from "@/assets/icons/services/cloudflare.svg"
import ClickhouseIcon from "@/components/base/icons/ClickhouseIcon.tsx"
import CouchdbIcon from "@/components/base/icons/CouchdbIcon.tsx"
import DindIcon from "@/components/base/icons/DindIcon.tsx"
import GithubIcon from "@/components/base/icons/GithubIcon.tsx"
import KafkaIcon from "@/components/base/icons/KafkaIcon.tsx"
import GitlabIcon from "@/components/base/icons/GitlabIcon.tsx"
import PostgresIcon from "@/components/base/icons/PostgresIcon.tsx"
import ProxyIcon from "@/components/base/icons/ProxyIcon.tsx"
import RedisIcon from "@/components/base/icons/RedisIcon.tsx"
import RegistryIcon from "@/components/base/icons/RegistryIcon.tsx"
import S3Icon from "@/components/base/icons/S3Icon.tsx"
import ServiceIcon from "@/components/base/icons/ServiceIcon.tsx"
import GrafanaIcon from "@/components/base/icons/GrafanaIcon.tsx"
import LokiIcon from "@/components/base/icons/LokiIcon.tsx"
import VictoriaMetricsIcon from "@/components/base/icons/VictoriaMetricsIcon.tsx"
import TempoIcon from "@/components/base/icons/TempoIcon.tsx"
import WebServerIcon from "@/components/base/icons/WebServerIcon.tsx"

export type HeroIconComponent = ComponentType<{className?: string}>

export const AAS_HERO_ICON_KINDS = [
    "postgres",
    "s3",
    "couchdb",
    "registry",
    "dind",
    "haproxy",
    "webserver",
    "gitlabRunner",
    "githubRunner",
    "dms",
    "redis",
    "clickhouse",
    "kafka",
    "grafana",
    "loki",
    "victoriametrics",
    "tempo",
] as const

export type AasHeroIconKind = typeof AAS_HERO_ICON_KINDS[number]

function DmsIcon({className}: {className?: string}) {
    return <img className={className} src={CloudflareIcon} alt=""/>
}

export const AAS_HERO_ICONS: Record<AasHeroIconKind, HeroIconComponent> = {
    postgres: PostgresIcon,
    s3: S3Icon,
    couchdb: CouchdbIcon,
    registry: RegistryIcon,
    dind: DindIcon,
    haproxy: ProxyIcon,
    webserver: WebServerIcon,
    gitlabRunner: GitlabIcon,
    githubRunner: GithubIcon,
    dms: DmsIcon,
    redis: RedisIcon,
    clickhouse: ClickhouseIcon,
    kafka: KafkaIcon,
    grafana: GrafanaIcon,
    loki: LokiIcon,
    victoriametrics: VictoriaMetricsIcon,
    tempo: TempoIcon,
}

// Every derived LabelService* value in internal/domain/service_labels.go must
// have an entry here. serviceHeroIcons.test.ts fails in pre-commit otherwise.
export const SERVICE_LABEL_HERO_ICONS: Record<string, HeroIconComponent> = {
    "service-pgaas": AAS_HERO_ICONS.postgres,
    "service-s3": AAS_HERO_ICONS.s3,
    "service-couchdb": AAS_HERO_ICONS.couchdb,
    "service-registry": AAS_HERO_ICONS.registry,
    "service-dind": AAS_HERO_ICONS.dind,
    "service-haproxy": AAS_HERO_ICONS.haproxy,
    "service-webserver": AAS_HERO_ICONS.webserver,
    "service-runner-gitlab": AAS_HERO_ICONS.gitlabRunner,
    "service-runner-github": AAS_HERO_ICONS.githubRunner,
    "service-dms": AAS_HERO_ICONS.dms,
    "service-redis": AAS_HERO_ICONS.redis,
    "service-clickhouse": AAS_HERO_ICONS.clickhouse,
    "service-kafka": AAS_HERO_ICONS.kafka,
    "service-core": ServiceIcon,
    "service-app": ServiceIcon,
    "service-grafana": AAS_HERO_ICONS.grafana,
    "service-loki": AAS_HERO_ICONS.loki,
    "service-victoriametrics": AAS_HERO_ICONS.victoriametrics,
    "service-tempo": AAS_HERO_ICONS.tempo,
}

export const PRODUCT_SCREEN_HERO_ICONS: Record<ProductScreen, HeroIconComponent> = {
    generic: ServiceIcon,
    redis: AAS_HERO_ICONS.redis,
    couchdb: AAS_HERO_ICONS.couchdb,
    clickhouse: AAS_HERO_ICONS.clickhouse,
    postgres: AAS_HERO_ICONS.postgres,
    registry: AAS_HERO_ICONS.registry,
    s3: AAS_HERO_ICONS.s3,
    webServer: AAS_HERO_ICONS.webserver,
    dind: AAS_HERO_ICONS.dind,
    githubRunner: AAS_HERO_ICONS.githubRunner,
    gitlabRunner: AAS_HERO_ICONS.gitlabRunner,
    grafana: AAS_HERO_ICONS.grafana,
    loki: AAS_HERO_ICONS.loki,
    victoriaMetrics: AAS_HERO_ICONS.victoriametrics,
    tempo: AAS_HERO_ICONS.tempo,
}

const SERVICE_TYPE_ICONS: Record<string, HeroIconComponent> = {
    postgres: AAS_HERO_ICONS.postgres,
    pgaas: AAS_HERO_ICONS.postgres,
    s3: AAS_HERO_ICONS.s3,
    couchdb: AAS_HERO_ICONS.couchdb,
    registry: AAS_HERO_ICONS.registry,
    dind: AAS_HERO_ICONS.dind,
    haproxy: AAS_HERO_ICONS.haproxy,
    webserver: AAS_HERO_ICONS.webserver,
    redis: AAS_HERO_ICONS.redis,
    clickhouse: AAS_HERO_ICONS.clickhouse,
    kafka: AAS_HERO_ICONS.kafka,
    grafana: AAS_HERO_ICONS.grafana,
    loki: AAS_HERO_ICONS.loki,
    victoriametrics: AAS_HERO_ICONS.victoriametrics,
    tempo: AAS_HERO_ICONS.tempo,
}

const NAME_PREFIX_ICONS: [string, HeroIconComponent][] = [
    ["pgaas_", AAS_HERO_ICONS.postgres],
    ["s3_", AAS_HERO_ICONS.s3],
    ["couchdb_", AAS_HERO_ICONS.couchdb],
    ["redis_", AAS_HERO_ICONS.redis],
    ["clickhouse_", AAS_HERO_ICONS.clickhouse],
    ["kafka_", AAS_HERO_ICONS.kafka],
    ["cr_", AAS_HERO_ICONS.registry],
    ["haproxy_", AAS_HERO_ICONS.haproxy],
    ["gitlab_runner_", AAS_HERO_ICONS.gitlabRunner],
    ["github_runner_", AAS_HERO_ICONS.githubRunner],
    ["grafana_", AAS_HERO_ICONS.grafana],
    ["loki_", AAS_HERO_ICONS.loki],
    ["victoriametrics_", AAS_HERO_ICONS.victoriametrics],
    ["tempo_", AAS_HERO_ICONS.tempo],
]

interface ResolveHeroIconInput {
    labels?: string[]
    serviceType?: string
    serviceName?: string
}

export function resolveServiceHeroIcon(
    {labels = [], serviceType = "", serviceName = ""}: ResolveHeroIconInput,
): HeroIconComponent {
    for (const label of labels) {
        const Icon = SERVICE_LABEL_HERO_ICONS[label]
        if (Icon) return Icon
    }

    const byType = SERVICE_TYPE_ICONS[serviceType.trim().toLowerCase()]
    if (byType) return byType

    const prefixMatch = NAME_PREFIX_ICONS.find(([prefix]) => serviceName.startsWith(prefix))
    return prefixMatch?.[1] ?? ServiceIcon
}
