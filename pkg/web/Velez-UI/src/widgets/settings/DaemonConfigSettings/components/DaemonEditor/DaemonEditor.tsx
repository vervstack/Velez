import {useEffect, useState} from "react"

import cls from "@/widgets/settings/DaemonConfigSettings/DaemonConfigSettings.module.css"
import Button from "@/components/base/Button.tsx"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import {SaveDaemonConfigMutation} from "@/processes/queries/settings.ts"

const DAEMON_CONFIG_PATH = "/etc/docker/daemon.json"

interface DaemonEditorProps {
    serverContent: string
    onReload: () => void
}

export default function DaemonEditor({serverContent, onReload}: DaemonEditorProps) {
    const toaster = useToaster()
    const saveMutation = SaveDaemonConfigMutation()
    const [draft, setDraft] = useState(serverContent)
    const [jsonError, setJsonError] = useState("")

    useEffect(() => {
        setDraft(serverContent)
        setJsonError("")
    }, [serverContent])

    function handleSave() {
        try {
            JSON.parse(draft)
        } catch {
            setJsonError("Content is not valid JSON. Fix the syntax before saving.")
            return
        }

        setJsonError("")
        saveMutation.mutate(draft, {
            onSuccess: (resp) => {
                if (resp.content !== undefined) {
                    setDraft(resp.content)
                }
                toaster.bake({title: "daemon.json saved", description: "Changes written to host daemon.json."})
            },
            onError: (err) => toaster.catchGrpc(err),
        })
    }

    return (
        <>
            <p className={cls.Description}>
                Editing host {DAEMON_CONFIG_PATH}. Restart Docker on the host manually for dockerd to apply changes.
            </p>
            <textarea
                className={cls.Editor}
                aria-label="daemon.json content"
                value={draft}
                onChange={(e) => setDraft(e.target.value)}
                spellCheck={false}
            />
            {jsonError && <p className={cls.ErrorText} role="alert">{jsonError}</p>}
            <div className={cls.Actions}>
                <Button variant="primary" disabled={saveMutation.isPending} onClick={handleSave}>
                    Save
                </Button>
                <Button variant="secondary" onClick={onReload}>
                    Reload
                </Button>
            </div>
        </>
    )
}
