import {GetCouchdbInstanceCredentialsQuery} from "@/processes/queries/couchdb.ts"
import Button from "@/components/base/Button.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import S3CredentialRow from "@/components/S3CredentialRow/S3CredentialRow.tsx"
import S3ListSkeleton from "@/components/S3ListSkeleton/S3ListSkeleton.tsx"

export default function CouchdbCredentials({instanceName}: {instanceName: string}) {
    const query = GetCouchdbInstanceCredentialsQuery(instanceName)
    function load() { void query.refetch() }
    if (query.isFetching && !query.data) return <S3ListSkeleton/>
    if (query.isError) return <QueryErrorState message="Failed to load credentials." onRetry={load}/>
    if (!query.data) return <Button onClick={load}>Load credentials</Button>
    return <div>
        <S3CredentialRow label="Admin username" value={query.data.adminUsername}/>
        <S3CredentialRow label="Admin password" value={query.data.adminPassword} isSecret/>
        <S3CredentialRow label="Internal URL" value={query.data.internalUrl}/>
        <S3CredentialRow label="External URL" value={query.data.externalUrl}/>
        <S3CredentialRow label="VPN URL" value={query.data.vpnUrl}/>
        {query.data.vpnFauxtonUrl && <a href={query.data.vpnFauxtonUrl} target="_blank" rel="noreferrer">Open Fauxton (VPN) ↗</a>}
        {query.data.fauxtonUrl && <a href={query.data.fauxtonUrl} target="_blank" rel="noreferrer">Open Fauxton ↗</a>}
    </div>
}
