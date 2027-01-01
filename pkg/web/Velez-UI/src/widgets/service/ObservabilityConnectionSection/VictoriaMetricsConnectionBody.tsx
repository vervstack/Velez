import cls from "@/widgets/service/ObservabilityConnectionSection/ObservabilityConnectionSection.module.css"
import {useGetVictoriaMetricsInstanceCredentialsQuery} from "@/processes/queries/victoria_metrics_aas.ts"
import CredentialRow from "@/widgets/service/ObservabilityConnectionSection/CredentialRow.tsx"
import ConnectionQueryState from "@/widgets/service/ObservabilityConnectionSection/ConnectionQueryState.tsx"

interface Props {
    serviceName: string
}

export default function VictoriaMetricsConnectionBody({serviceName}: Props) {
    const query = useGetVictoriaMetricsInstanceCredentialsQuery(serviceName, true)
    const data = query.data

    return (
        <ConnectionQueryState
            isLoading={query.isLoading || (query.isFetching && !data)}
            isError={query.isError}
            errorMessage="Failed to load VictoriaMetrics connection details."
            onRetry={() => void query.refetch()}
        >
            <div className={cls.Rows}>
                <CredentialRow label="Internal endpoint" value={data?.internalEndpoint}/>
                <CredentialRow label="External endpoint" value={data?.externalEndpoint}/>
                <CredentialRow label="VPN endpoint" value={data?.vpnEndpoint}/>
            </div>
        </ConnectionQueryState>
    )
}
