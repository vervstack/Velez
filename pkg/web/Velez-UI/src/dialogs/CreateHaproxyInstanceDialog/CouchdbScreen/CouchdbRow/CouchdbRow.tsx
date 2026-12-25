import {Dropdown} from "@vervstack/chures"
import {useState} from "react"

import type {CouchdbBackend} from "@/app/api/velez/haproxy_api.pb"
import {CouchdbBackendRole} from "@/processes/api/haproxy.ts"
import Button from "@/components/base/Button.tsx"
import {haproxyService} from "@/processes/api/haproxy.ts"
import cls from "@/dialogs/CreateHaproxyInstanceDialog/CreateHaproxyInstanceDialog.module.css"

interface Props {
    backend: CouchdbBackend
    sidecarContainerId?: string
    isFirst: boolean
    onRoleChange(role: CouchdbBackendRole): void
    onRemove(): void
}

const ROLE_OPTIONS = [
    {id: CouchdbBackendRole.BACKUP, name: "Backup"},
    {id: CouchdbBackendRole.BALANCED, name: "Balanced"},
]

export default function CouchdbRow({backend, sidecarContainerId, isFirst, onRoleChange, onRemove}: Props) {
    const [isChecking, setIsChecking] = useState(false)
    const [error, setError] = useState("")

    function retest() {
        setIsChecking(true)
        setError("")

        haproxyService.validateCouchdbBackend({backend, sidecarContainerId})
            .then((result) => {
                if (!result.ok) setError(result.errorMessage || "CouchDB is unavailable.")
            })
            .catch((failure: unknown) => {
                setError(failure instanceof Error ? failure.message : String(failure))
            })
            .finally(() => setIsChecking(false))
    }

    const targetLabel = backend.velezService || backend.endpoint?.host || backend.name || ""

    return (
        <div className={cls.Backend}>
            <div className={cls.Actions}>
                <strong>{targetLabel}</strong>
                {isFirst && <span className={cls.Master}>Initial active</span>}
            </div>
            {!isFirst && (
                <Dropdown label="Role" options={ROLE_OPTIONS} value={[backend.role ?? CouchdbBackendRole.BACKUP]}
                          onChange={([id]) => onRoleChange(id === CouchdbBackendRole.BALANCED ?
                              CouchdbBackendRole.BALANCED : CouchdbBackendRole.BACKUP)} portal/>
            )}
            <div className={cls.Actions}>
                <small role="status" className={error ? cls.Unreachable : cls.Reachable}>
                    {isChecking ? "Checking…" : error || "Not checked yet"}
                </small>
                <Button sm variant="secondary" disabled={isChecking} onClick={retest}>Test /_up</Button>
                <Button sm variant="secondary" onClick={onRemove}>Remove</Button>
            </div>
        </div>
    )
}
