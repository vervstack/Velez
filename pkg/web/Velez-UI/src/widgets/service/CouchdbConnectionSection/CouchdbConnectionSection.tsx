import cls from "@/widgets/service/PgConnectionSection/PgConnectionSection.module.css"
import {formatPortMapping} from "@/processes/mappings/ports.ts"
import {useListCouchdbInstancesQuery} from "@/processes/queries/couchdb.ts"
import CouchdbCredentials from "@/widgets/CouchdbCredentials/CouchdbCredentials.tsx"
import CouchdbReplicationSection from "@/widgets/service/CouchdbConnectionSection/components/CouchdbReplicationSection.tsx"

export default function CouchdbConnectionSection({serviceName}: {serviceName: string}) {
    const query = useListCouchdbInstancesQuery()
    const instance = query.data?.instances?.find((item) => item.name === serviceName)
    return <div className={cls.PgConnectionSectionContainer}>
        <span className={cls.SectionTitle}>Connection</span>
        {instance && <div className={cls.PortRow}>
            <span className={cls.Label}>Port</span>
            <span className={cls.Value}>{formatPortMapping(instance.port, instance.exposedPort)}</span>
        </div>}
        <CouchdbCredentials instanceName={serviceName}/>
        <CouchdbReplicationSection serviceName={serviceName}/>
    </div>
}
