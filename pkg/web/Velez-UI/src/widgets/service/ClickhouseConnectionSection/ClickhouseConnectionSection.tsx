import cls from "@/widgets/service/ClickhouseConnectionSection/ClickhouseConnectionSection.module.css"
import {GetClickhouseInstanceCredentialsQuery} from "@/processes/queries/clickhouse.ts"
import Button from "@/components/base/Button.tsx"
import S3CredentialRow from "@/components/S3CredentialRow/S3CredentialRow.tsx"
import SkeletonLoader from "@/components/base/SkeletonLoader.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import ClickhouseTopologySection from "@/widgets/service/ClickhouseConnectionSection/ClickhouseTopologySection.tsx"
import ClickhouseDatabasesSection from "@/widgets/service/ClickhouseConnectionSection/ClickhouseDatabasesSection.tsx"

interface Props {
    serviceName: string
}

export default function ClickhouseConnectionSection({serviceName}: Props) {
    const query = GetClickhouseInstanceCredentialsQuery(serviceName)

    function renderCredentials() {
        if (query.isLoading) {
            return (
                <div className={cls.Skeletons}>
                    <SkeletonLoader shape="block" height="2rem"/>
                    <SkeletonLoader shape="block" height="2rem"/>
                    <SkeletonLoader shape="block" height="2rem"/>
                </div>
            )
        }

        if (query.isError || !query.data) {
            return (
                <div className={cls.ErrorBlock}>
                    <QueryErrorState message="Failed to load ClickHouse credentials." onRetry={() => query.refetch()}/>
                    <Button onClick={() => query.refetch()}>Retry</Button>
                </div>
            )
        }

        const data = query.data
        return (
            <div className={cls.RowsWrapper}>
                <S3CredentialRow label="Admin username" value={data.adminUsername}/>
                <S3CredentialRow label="Admin password" value={data.adminPassword} isSecret/>
                <S3CredentialRow label="Internal HTTP" value={data.internalHttpUrl}/>
                {data.externalHttpUrl && <S3CredentialRow label="External HTTP" value={data.externalHttpUrl}/>}
                {data.vpnHttpUrl && <S3CredentialRow label="VPN HTTP" value={data.vpnHttpUrl}/>}
                <S3CredentialRow label="Internal TCP" value={data.internalTcpEndpoint}/>
                {data.externalTcpEndpoint && <S3CredentialRow label="External TCP" value={data.externalTcpEndpoint}/>}
                <S3CredentialRow label="Group / shard" value={`${data.group || "-"} / ${data.shard ?? 1}`}/>
                {data.webUiUrl && (
                    <a className={cls.ConsoleLink} href={data.webUiUrl} target="_blank" rel="noreferrer">
                        Open ClickHouse Play console
                    </a>
                )}
            </div>
        )
    }

    return (
        <div className={cls.ClickhouseConnectionSectionContainer}>
            <span className={cls.SectionTitle}>Connection</span>
            {renderCredentials()}
            <ClickhouseTopologySection serviceName={serviceName}/>
            <ClickhouseDatabasesSection serviceName={serviceName}/>
        </div>
    )
}
