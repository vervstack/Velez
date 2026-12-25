import {useState} from "react"

import type {CouchdbBackend} from "@/app/api/velez/haproxy_api.pb"
import {CouchdbBackendRole} from "@/processes/api/haproxy.ts"
import Button from "@/components/base/Button.tsx"
import type {StepScreenProps} from "@/dialogs/StepsDialog/Step.ts"
import type {HaproxyWizardContext} from "@/dialogs/CreateHaproxyInstanceDialog/haproxyWizardContext.ts"
import cls from "@/dialogs/CreateHaproxyInstanceDialog/CreateHaproxyInstanceDialog.module.css"
import CouchdbEditor from "@/dialogs/CreateHaproxyInstanceDialog/CouchdbScreen/CouchdbEditor/CouchdbEditor.tsx"
import CouchdbRow from "@/dialogs/CreateHaproxyInstanceDialog/CouchdbScreen/CouchdbRow/CouchdbRow.tsx"

export default function CouchdbScreen(props: StepScreenProps<HaproxyWizardContext>) {
    const {couchdbBackends, sidecarContainerId, updateContext} = props
    const [isAdding, setIsAdding] = useState(false)

    function addBackend(backend: CouchdbBackend) {
        updateContext({couchdbBackends: [...couchdbBackends, backend]})
        setIsAdding(false)
    }

    function setRole(index: number, role: CouchdbBackendRole) {
        const updated = couchdbBackends.map((backend, position) => position === index ? {...backend, role} : backend)
        updateContext({couchdbBackends: updated})
    }

    function removeBackend(index: number) {
        const remaining = couchdbBackends.filter((_, position) => position !== index)
        const updated = remaining.map((backend, position) =>
            position === 0 ? {...backend, role: CouchdbBackendRole.PRIMARY} : backend)
        updateContext({couchdbBackends: updated})
    }

    return (
        <div className={cls.Fields}>
            {couchdbBackends.length === 0 && (
                <small>Add the CouchDB currently serving traffic first (Active), then the CouchDB on the target server as Backup.</small>
            )}
            {couchdbBackends.map((backend, index) => (
                <CouchdbRow key={backend.name} backend={backend} sidecarContainerId={sidecarContainerId}
                            isFirst={index === 0} onRoleChange={(role) => setRole(index, role)}
                            onRemove={() => removeBackend(index)}/>
            ))}
            {isAdding ? (
                <CouchdbEditor backends={couchdbBackends} sidecarContainerId={sidecarContainerId}
                               onAdd={addBackend} onCancel={() => setIsAdding(false)}/>
            ) : (
                <div className={cls.Actions}>
                    <Button variant="secondary" onClick={() => setIsAdding(true)}>
                        + Add instance
                    </Button>
                </div>
            )}
        </div>
    )
}
