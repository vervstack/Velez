import HeadscaleIcon from '@/assets/icons/services/headscale.svg'
import {useListVcnNetworksQuery} from '@/processes/queries/vcn.ts'
import cls from '@/widgets/service/ServiceHero/ServiceHero.module.css'

import { useGetServiceAboutQuery, useGetServiceMetricsQuery } from '@/processes/queries/services'
import { deriveRunnerDisplayName, isGitlabRunnerName } from '@/processes/mappings/runnerDisplay.ts'
import GitlabIcon from '@/components/base/icons/GitlabIcon.tsx'
import PostgresIcon from '@/components/base/icons/PostgresIcon.tsx'
import S3Icon from '@/components/base/icons/S3Icon.tsx'
import DindIcon from '@/components/base/icons/DindIcon.tsx'
import ProxyIcon from '@/components/base/icons/ProxyIcon.tsx'
import RegistryIcon from '@/components/base/icons/RegistryIcon.tsx'
import ObservabilityTools from '@/widgets/service/ObservabilityTools/ObservabilityTools.tsx'

interface ServiceHeroProps {
    serviceName: string
    serviceStatus?: string
    labels?: string[]
}

// Velez can run as a bare binary, not a container, in which case the
// container-stats path behind GetServiceMetrics finds no container to read.
// Mirrors the backend velezServiceName constant.
const VELEZ_BINARY_SERVICE_NAME = 'velez'

function BinaryMetricsNotice() {
    return (
        <div className={cls.BinaryNoticeWrapper}>
            <span className={cls.BinaryNoticeText}>Running as a binary. Can't collect this data</span>
        </div>
    )
}

function statusDotClass(status?: string): string {
    if (!status || status === 'stopped' || status === 'failed') return cls.dotDisabled
    if (status === 'degraded') return cls.dotDegraded
    return cls.dotRunning
}

function progressBarFillClass(pct: number): string {
    if (pct > 80) return cls.fillDanger
    if (pct > 60) return cls.fillWarning
    return cls.fillNormal
}

interface MetricTileProps {
    label: string
    value: string
    sub: string
    barPct?: number
}

function MetricTile({ label, value, sub, barPct }: MetricTileProps) {
    return (
        <div className={cls.MetricTile}>
            <span className={cls.TileLabel}>{label}</span>
            <span className={cls.TileValue}>{value}</span>
            {barPct !== undefined && (
                <div className={cls.ProgressBar}>
                    <div
                        className={`${cls.ProgressFill} ${progressBarFillClass(barPct)}`}
                        style={{ width: `${Math.min(barPct, 100)}%` }}
                    />
                </div>
            )}
            <span className={cls.TileSub}>{sub}</span>
        </div>
    )
}

export default function ServiceHero({serviceName, serviceStatus, labels = []}: ServiceHeroProps) {
    const aboutQuery = useGetServiceAboutQuery(serviceName)
    const {data: about} = aboutQuery
    const networksQuery = useListVcnNetworksQuery()
    const network = networksQuery.data?.find(item => item.serviceName === serviceName)
    const {data: metrics} = useGetServiceMetricsQuery(serviceName)

    const replicas = metrics?.replicas ?? '—'
    const uptime = metrics?.uptime ?? '—'
    const cpu = metrics?.cpu
    const mem = metrics?.mem ?? 0
    const memMax = metrics?.memMax ?? 0

    const isBinary = serviceName === VELEZ_BINARY_SERVICE_NAME
    const hasContainers = (metrics?.replicasDesired ?? 0) > 0
    const showBinaryNotice = isBinary && metrics !== undefined && !hasContainers

    const cpuLabel = cpu !== undefined ? `${cpu.toFixed(1)}%` : '—'
    const memLabel = mem > 0 ? `${mem} MiB` : '—'
    const memSub = memMax > 0 ? `of ${memMax} MiB` : 'no limit'
    const cpuPct = cpu
    const memPct = memMax > 0 ? (mem / memMax) * 100 : 0

    const displayName = network?.name || about?.originalName || deriveRunnerDisplayName(serviceName)
    const description = about?.description || 'No description available.'
    const type = `${labels.join(' ')} ${about?.type ?? ''} ${serviceName}`.toLowerCase()
    const Icon = type.includes('pgaas') || type.includes('postgres') ? PostgresIcon
        : type.includes('s3') ? S3Icon
        : type.includes('dind') ? DindIcon
        : type.includes('haproxy') || type.includes('webserver') ? ProxyIcon
        : type.includes('registry') ? RegistryIcon
        : type.includes('gitlab') || type.includes('runner') || isGitlabRunnerName(serviceName) ? GitlabIcon
        : null
    const port = about?.port || ''
    const repo = about?.repo || ''

    return (
        <div className={cls.ServiceHeroContainer}>
            <div className={cls.LeftWrapper}>
                <div className={cls.NameRow}>
                    <span className={`${cls.StatusDot} ${statusDotClass(serviceStatus)}`} />
                    {network ? <img className={cls.HeroIcon} src={HeadscaleIcon} alt=""/> : Icon ? <Icon className={cls.HeroIcon}/> : <span className={cls.IconBadge} aria-hidden="true">{(about?.type || serviceName).slice(0, 2).toUpperCase()}</span>}
                    <h1 className={cls.ServiceName}>{aboutQuery.isLoading || networksQuery.isLoading ? "" : displayName}</h1>
                </div>

                <p className={cls.Description}>{description}</p>

                <div className={cls.MetaTagsRow}>
                    {port && <><span className={cls.MetaLabel}>port</span><code className={cls.CodeTag}>{port}</code></>}
                    {repo && <><span className={cls.MetaLabel}>repo</span><code className={cls.CodeTag}>{repo}</code></>}
                </div>
            </div>

            <div className={cls.RightWrapper}>
                <div className={cls.MetricsGridWrapper}>
                    <div className={cls.MetricsGrid}>
                        <MetricTile label="Replicas" value={replicas} sub="running / desired" />
                        <MetricTile label="Uptime" value={uptime} sub="since last deploy" />
                        <MetricTile label="CPU" value={cpuLabel} sub="avg across pods" barPct={cpuPct} />
                        <MetricTile label="Memory" value={memLabel} sub={memSub} barPct={memPct} />
                    </div>
                    {showBinaryNotice && <BinaryMetricsNotice />}
                </div>
                <ObservabilityTools/>
            </div>
        </div>
    )
}
