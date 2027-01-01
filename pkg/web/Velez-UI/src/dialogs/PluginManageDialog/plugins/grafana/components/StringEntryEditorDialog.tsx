import {useState} from "react"

import cls from "@/dialogs/PluginManageDialog/plugins/grafana/GrafanaPluginForm.module.css"
import {normalizeListEntry, validateListEntry} from "@/dialogs/PluginManageDialog/plugins/grafana/processes/grafanaFormModel.ts"
import LocalDialogOverlay from "@/dialogs/PluginManageDialog/plugins/grafana/components/LocalDialogOverlay.tsx"
import Button from "@/components/base/Button.tsx"
import Input from "@/components/base/Input.tsx"
import DialogShell from "@/components/DialogShell/DialogShell.tsx"

interface Props {
    listTitle: string
    initialValue: string
    otherItems: string[]
    onSave: (normalizedValue: string) => void
    onClose: () => void
}

export default function StringEntryEditorDialog({listTitle, initialValue, otherItems, onSave, onClose}: Props) {
    const [value, setValue] = useState(initialValue)
    const [error, setError] = useState<string | undefined>(undefined)
    const isEdit = initialValue !== ""

    function handleChange(next: string) {
        setValue(next)
        if (error) setError(validateListEntry(next))
    }

    function handleSave() {
        const validationError = validateListEntry(value)
        if (validationError) {
            setError(validationError)
            return
        }
        const normalized = normalizeListEntry(value)
        if (otherItems.includes(normalized)) {
            setError("This name is already in the list")
            return
        }
        onSave(normalized)
        onClose()
    }

    return (
        <LocalDialogOverlay onClose={onClose}>
            <DialogShell title={isEdit ? `Edit ${listTitle} entry` : `Add ${listTitle} entry`} onClose={onClose}>
                <div className={cls.DialogFields}>
                    <p className={cls.HintText}>
                        Enter an exact Verv service name (e.g. <code>pgaas_main</code>) or container name.
                        Leading <code>/</code> is stripped automatically.
                    </p>
                    <Input
                        label="Service or container name"
                        inputValue={value}
                        onChange={handleChange}
                        placeholder="Service name (VERV_SERVICE) or container name"
                        error={error}
                    />
                    <div className={cls.ActionsRow}>
                        <Button variant="secondary" onClick={onClose}>Cancel</Button>
                        <Button variant="primary" onClick={handleSave} disabled={!value.trim()}>
                            {isEdit ? "Save" : "Add"}
                        </Button>
                    </div>
                </div>
            </DialogShell>
        </LocalDialogOverlay>
    )
}
