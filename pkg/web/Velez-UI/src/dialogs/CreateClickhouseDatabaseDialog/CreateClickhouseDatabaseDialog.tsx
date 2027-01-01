import {useState} from "react"
import {Checkbox} from "@vervstack/chures"

import cls from "@/dialogs/CreateClickhouseDatabaseDialog/CreateClickhouseDatabaseDialog.module.css"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import {validateClickhouseDatabaseName} from "@/processes/mappings/clickhouse.ts"
import {CreateClickhouseDatabaseMutation} from "@/processes/queries/clickhouse.ts"
import Button from "@/components/base/Button.tsx"
import DialogShell from "@/components/DialogShell/DialogShell.tsx"
import Input from "@/components/base/Input.tsx"

interface Props {
    instanceName: string
}

export default function CreateClickhouseDatabaseDialog({instanceName}: Props) {
    const [databaseName, setDatabaseName] = useState("")
    const [replicated, setReplicated] = useState(true)
    const [touched, setTouched] = useState(false)

    const {CloseDialog} = useDialog()
    const toaster = useToaster()
    const createDatabase = CreateClickhouseDatabaseMutation()

    const trimmed = databaseName.trim()
    const nameError = validateClickhouseDatabaseName(trimmed) || (!trimmed && touched ? "Database name is required." : undefined)

    function handleCreate() {
        if (!trimmed || validateClickhouseDatabaseName(trimmed)) return

        createDatabase.mutateAsync({instanceName, name: trimmed, replicated})
            .then(() => {
                toaster.bake({title: "Database created", description: trimmed, level: "Info"})
                CloseDialog()
            })
            .catch(toaster.catchGrpc)
    }

    return (
        <div className={cls.CreateClickhouseDatabaseDialogContainer}>
            <DialogShell title={`Create database in ${instanceName}`} onClose={CloseDialog}>
                <div className={cls.FieldsWrapper}>
                    <Input label="Database name" inputValue={databaseName} onChange={setDatabaseName}
                           onLeave={() => setTouched(true)} error={nameError}/>
                    <Checkbox label="Replicated (create on all replicas of this shard)" checked={replicated}
                              onChange={setReplicated}/>
                </div>
                <div className={cls.ActionsRow}>
                    <Button variant="secondary" onClick={CloseDialog} disabled={createDatabase.isPending}>Cancel</Button>
                    <Button variant="primary" onClick={handleCreate}
                            disabled={!trimmed || Boolean(validateClickhouseDatabaseName(trimmed)) || createDatabase.isPending}>
                        {createDatabase.isPending ? "Creating…" : "Create"}
                    </Button>
                </div>
            </DialogShell>
        </div>
    )
}
