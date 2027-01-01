import cls from "@/widgets/service/ObservabilityConnectionSection/ObservabilityConnectionSection.module.css"
import {useGetTempoInstanceCredentialsQuery} from "@/processes/queries/tempo_aas.ts"
import CredentialRow from "@/widgets/service/ObservabilityConnectionSection/CredentialRow.tsx"
import ConnectionQueryState from "@/widgets/service/ObservabilityConnectionSection/ConnectionQueryState.tsx"

interface Props {
    serviceName: string
}

export default function TempoConnectionBody({serviceName}: Props) {
    const query = useGetTempoInstanceCredentialsQuery(serviceName, true)
    const data = query.data

    return (
        <ConnectionQueryState
            isLoading={query.isLoading || (query.isFetching && !data)}
            isError={query.isError}
            errorMessage="Failed to load Tempo connection details."
            onRetry={() => void query.refetch()}
        >
            <div className={cls.Rows}>
                <CredentialRow label="Internal endpoint" value={data?.internalEndpoint}/>
                <CredentialRow label="External endpoint" value={data?.externalEndpoint}/>
                <CredentialRow label="VPN endpoint" value={data?.vpnEndpoint}/>
                <CredentialRow label="OTLP gRPC endpoint" value={data?.otlpGrpcEndpoint}/>
                <CredentialRow label="OTLP HTTP endpoint" value={data?.otlpHttpEndpoint}/>
            </div>
        </ConnectionQueryState>
    )
}
