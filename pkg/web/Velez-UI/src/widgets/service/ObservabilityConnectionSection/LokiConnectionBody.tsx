import cls from "@/widgets/service/ObservabilityConnectionSection/ObservabilityConnectionSection.module.css"
import {useGetLokiInstanceCredentialsQuery} from "@/processes/queries/loki_aas.ts"
import CredentialRow from "@/widgets/service/ObservabilityConnectionSection/CredentialRow.tsx"
import ConnectionQueryState from "@/widgets/service/ObservabilityConnectionSection/ConnectionQueryState.tsx"

interface Props {
    serviceName: string
}

export default function LokiConnectionBody({serviceName}: Props) {
    const query = useGetLokiInstanceCredentialsQuery(serviceName, true)
    const data = query.data

    return (
        <ConnectionQueryState
            isLoading={query.isLoading || (query.isFetching && !data)}
            isError={query.isError}
            errorMessage="Failed to load Loki connection details."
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
