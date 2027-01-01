import cls from "@/widgets/service/ObservabilityConnectionSection/ObservabilityConnectionSection.module.css"
import {useGetGrafanaInstanceCredentialsQuery} from "@/processes/queries/grafana_aas.ts"
import CredentialRow from "@/widgets/service/ObservabilityConnectionSection/CredentialRow.tsx"
import ConnectionQueryState from "@/widgets/service/ObservabilityConnectionSection/ConnectionQueryState.tsx"

interface Props {
    serviceName: string
}

export default function GrafanaConnectionBody({serviceName}: Props) {
    const query = useGetGrafanaInstanceCredentialsQuery(serviceName, true)
    const data = query.data
    const browserUrl = data?.browserUrl || data?.externalEndpoint

    return (
        <ConnectionQueryState
            isLoading={query.isLoading || (query.isFetching && !data)}
            isError={query.isError}
            errorMessage="Failed to load Grafana connection details."
            onRetry={() => void query.refetch()}
        >
            <div className={cls.Rows}>
                <CredentialRow label="Admin username" value={data?.adminUsername}/>
                <CredentialRow label="Admin password" value={data?.adminPassword} isSecret/>
                <CredentialRow label="Internal endpoint" value={data?.internalEndpoint}/>
                <CredentialRow label="External endpoint" value={data?.externalEndpoint}/>
                <CredentialRow label="VPN endpoint" value={data?.vpnEndpoint}/>
            </div>
            {browserUrl && (
                <div className={cls.OpenLinkRow}>
                    <a className={cls.OpenLink} href={browserUrl} target="_blank" rel="noopener noreferrer">
                        Open Grafana
                    </a>
                </div>
            )}
        </ConnectionQueryState>
    )
}
