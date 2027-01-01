import cls from "@/widgets/service/RedisConnectionSection/RedisConnectionSection.module.css"
import {GetRedisInstanceCredentialsQuery} from "@/processes/queries/redis.ts"
import Button from "@/components/base/Button.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import S3CredentialRow from "@/components/S3CredentialRow/S3CredentialRow.tsx"
import S3ListSkeleton from "@/components/S3ListSkeleton/S3ListSkeleton.tsx"
import RedisTopologySection from "@/widgets/service/RedisConnectionSection/components/RedisTopologySection.tsx"

interface Props {
    serviceName: string
}

export default function RedisConnectionSection({serviceName}: Props) {
    const credentialsQuery = GetRedisInstanceCredentialsQuery(serviceName)
    const credentials = credentialsQuery.data

    function handleLoad() {
        void credentialsQuery.refetch()
    }

    return (
        <div className={cls.RedisConnectionSectionContainer}>
            <h2 className={cls.SectionTitle}>Connection</h2>
            {credentialsQuery.isFetching && !credentials && <S3ListSkeleton/>}
            {credentialsQuery.isError && (
                <QueryErrorState message="Failed to load Redis credentials." onRetry={handleLoad}/>
            )}
            {!credentialsQuery.isFetching && !credentialsQuery.isError && !credentials && (
                <div className={cls.LoadRow}>
                    <span className={cls.Hint}>Credentials are only fetched on request.</span>
                    <Button variant="primary" size="action" onClick={handleLoad}>Load credentials</Button>
                </div>
            )}
            {credentials && (
                <div className={cls.Rows}>
                    <S3CredentialRow label="Admin password" value={credentials.adminPassword} isSecret/>
                    <S3CredentialRow label="Internal endpoint" value={credentials.internalEndpoint}/>
                    <S3CredentialRow label="External endpoint" value={credentials.externalEndpoint}/>
                    <S3CredentialRow label="VPN endpoint" value={credentials.vpnEndpoint}/>
                    <S3CredentialRow label="Current master" value={credentials.currentMasterEndpoint}/>
                    <S3CredentialRow label="Replicas" value={credentials.replicaEndpoints?.join(", ")}/>
                    <S3CredentialRow label="Sentinels" value={credentials.sentinelEndpoints?.join(", ")}/>
                </div>
            )}
            <RedisTopologySection serviceName={serviceName}/>
        </div>
    )
}
