import type {HaproxyInstance} from "@/app/api/velez/haproxy_api.pb"
import {HaproxyEngine} from "@/processes/api/haproxy.ts"
import cls from "@/pages/haproxy/HaproxyPage.module.css"
import CouchdbDetail from "@/pages/haproxy/components/HaproxyInstanceDetail/CouchdbDetail.tsx"
import PostgresDetail from "@/pages/haproxy/components/HaproxyInstanceDetail/PostgresDetail.tsx"

interface Props {
    instance: HaproxyInstance
}

export default function HaproxyInstanceDetail({instance}: Props) {
    const isCouchdb = instance.engine === HaproxyEngine.HAPROXY_ENGINE_COUCHDB

    return (
        <section className={cls.Detail}>
            <h2>{instance.name}</h2>
            {isCouchdb ? <CouchdbDetail instance={instance}/> : <PostgresDetail instance={instance}/>}
        </section>
    )
}
