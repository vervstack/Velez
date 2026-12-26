import {useState} from "react"
import {Checkbox} from "@vervstack/chures"

import cls from "@/dialogs/SetupCouchdbReplicationDialog/SetupCouchdbReplicationDialog.module.css"

import type {GetCouchdbReplicationStatusResponse, SetupCouchdbReplicationRequest} from "@/app/api/velez/couchdb_api.pb"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import Button from "@/components/base/Button.tsx"
import InfoMark from "@/components/base/InfoMark.tsx"
import Input from "@/components/base/Input.tsx"
import DialogShell from "@/components/DialogShell/DialogShell.tsx"
import {SetupCouchdbReplicationMutation} from "@/processes/queries/couchdb.ts"

export const REPLICATE_SECURITY_LABEL = "replicate security data too"
export const REPLICATE_SECURITY_TOOLTIP = "when off - users and passwords won't be replicated. Without them you might not get access to replicated files"

interface Props {
    instanceName: string
    initial?: GetCouchdbReplicationStatusResponse
}

export default function SetupCouchdbReplicationDialog({instanceName, initial}: Props) {
    const {CloseDialog} = useDialog()
    const toaster = useToaster()
    const setup = SetupCouchdbReplicationMutation()

    const [sourceUrl, setSourceUrl] = useState(initial?.sourceUrl ?? "")
    const [username, setUsername] = useState("admin")
    const [password, setPassword] = useState("")
    const [replicateSecurity, setReplicateSecurity] = useState(initial?.replicateSecurity ?? true)
    const [touched, setTouched] = useState(false)

    const isEdit = Boolean(initial?.configured)
    const urlMissing = !sourceUrl.trim()
    const passwordMissing = !password && !isEdit
    const canSubmit = !urlMissing && !passwordMissing && !setup.isPending

    function buildRequest(): SetupCouchdbReplicationRequest {
        const req: SetupCouchdbReplicationRequest = {
            targetInstance: instanceName,
            sourceUrl: sourceUrl.trim(),
            sourceUsername: username.trim() || "admin",
            replicateSecurity,
        }
        if (password) req.sourcePassword = password
        return req
    }

    function handleSubmit() {
        setTouched(true)
        if (!canSubmit) return

        setup.mutateAsync(buildRequest())
            .then(() => {
                toaster.bake({title: "Replication configured", description: `${instanceName} pulls from ${sourceUrl.trim()}`, level: "Info"})
                CloseDialog()
            })
            .catch(toaster.catchGrpc)
    }

    return <div className={cls.DialogContainer}>
        <DialogShell title={isEdit ? "Update replication" : "Set up replication"} onClose={CloseDialog}>
            <p className={cls.Hint}>This instance pulls continuously from the source CouchDB using its built-in replicator.</p>
            <Input
                label="Source CouchDB URL"
                inputValue={sourceUrl}
                onChange={setSourceUrl}
                onLeave={() => setTouched(true)}
                placeholder="http://100.64.0.9:5984"
                hint="Reachable from this CouchDB container (for example over the tailnet). Do not embed credentials in the URL."
                error={touched && urlMissing ? "Source CouchDB URL is required." : undefined}
            />
            <Input label="Source username" inputValue={username} onChange={setUsername} autoComplete="off"/>
            <Input
                label="Source password"
                type="password"
                inputValue={password}
                onChange={setPassword}
                autoComplete="off"
                placeholder={isEdit ? "Leave blank to keep saved password" : undefined}
                error={touched && passwordMissing ? "Source password is required." : undefined}
            />
            <div className={cls.ToggleRow}>
                <Checkbox label={REPLICATE_SECURITY_LABEL} checked={replicateSecurity} onChange={setReplicateSecurity}/>
                <InfoMark tooltip={REPLICATE_SECURITY_TOOLTIP}/>
            </div>
            <div className={cls.ActionsRow}>
                <Button variant="secondary" onClick={CloseDialog} disabled={setup.isPending}>Cancel</Button>
                <Button variant="primary" onClick={handleSubmit} disabled={!canSubmit}>
                    {setup.isPending ? "Applying…" : isEdit ? "Save" : "Set up replication"}
                </Button>
            </div>
        </DialogShell>
    </div>
}
