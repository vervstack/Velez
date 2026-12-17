import {useState} from "react"

import cls from "@/dialogs/CreateCouchdbDatabaseDialog/CreateCouchdbDatabaseDialog.module.css"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import {CreateCouchdbDatabaseMutation} from "@/processes/queries/couchdb.ts"
import Button from "@/components/base/Button.tsx"
import DialogShell from "@/components/DialogShell/DialogShell.tsx"
import Input from "@/components/base/Input.tsx"
import {buildCreateCouchdbDatabaseRequest} from "@/dialogs/CreateCouchdbDatabaseDialog/processes/buildCreateCouchdbDatabaseRequest.ts"

interface Props {
    instanceName: string
}

export default function CreateCouchdbDatabaseDialog({instanceName}: Props) {
    const [databaseName, setDatabaseName] = useState("")
    const [hasNameBeenTouched, setHasNameBeenTouched] = useState(false)

    const {CloseDialog} = useDialog()
    const toaster = useToaster()
    const createDatabase = CreateCouchdbDatabaseMutation()

    const req = buildCreateCouchdbDatabaseRequest(instanceName, databaseName)

    function handleCreate() {
        if (!req) return

        createDatabase.mutateAsync(req)
            .then(function handleCreated() {
                toaster.bake({title: "Database created", description: req.name ?? "", level: "Info"})
                CloseDialog()
            })
            .catch(toaster.catchGrpc)
    }

    return (
        <div className={cls.CreateCouchdbDatabaseDialogContainer}>
            <DialogShell title={`Create database in ${instanceName}`} onClose={CloseDialog}>
                <div className={cls.FieldsWrapper}>
                    <Input label="Database name" inputValue={databaseName} onChange={setDatabaseName}
                           onLeave={() => setHasNameBeenTouched(true)}
                           error={hasNameBeenTouched && !databaseName.trim() ? "Database name is required." : undefined}/>
                </div>
                <div className={cls.ActionsRow}>
                    <Button variant="secondary" onClick={CloseDialog} disabled={createDatabase.isPending}>
                        Cancel
                    </Button>
                    <Button variant="primary" onClick={handleCreate} disabled={createDatabase.isPending || !req}>
                        {createDatabase.isPending ? "Creating…" : "Create"}
                    </Button>
                </div>
            </DialogShell>
        </div>
    )
}
