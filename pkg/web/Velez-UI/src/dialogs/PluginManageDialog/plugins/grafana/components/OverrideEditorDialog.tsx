import {useState} from "react"
import {Dropdown} from "@vervstack/chures"

import cls from "@/dialogs/PluginManageDialog/plugins/grafana/GrafanaPluginForm.module.css"
import {
    serviceTypeLabel,
    SERVICE_TYPE_OPTIONS,
    validateUrlTemplate,
} from "@/dialogs/PluginManageDialog/plugins/grafana/processes/grafanaFormModel.ts"
import LocalDialogOverlay from "@/dialogs/PluginManageDialog/plugins/grafana/components/LocalDialogOverlay.tsx"
import Button from "@/components/base/Button.tsx"
import Input from "@/components/base/Input.tsx"
import DialogShell from "@/components/DialogShell/DialogShell.tsx"

interface Props {
    dialogTitle: string
    overrides: Record<string, string>
    initialKey: string
    isEdit: boolean
    onSave: (key: string, url: string) => void
    onClose: () => void
}

export default function OverrideEditorDialog({
    dialogTitle, overrides, initialKey, isEdit, onSave, onClose,
}: Props) {
    const [selectedType, setSelectedType] = useState(initialKey)
    const [urlValue, setUrlValue] = useState(isEdit ? (overrides[initialKey] ?? "") : "")
    const [urlError, setUrlError] = useState<string | undefined>(undefined)
    const [typeError, setTypeError] = useState<string | undefined>(undefined)

    function handleTypeChange(value: string[]) {
        const nextType = value[0] ?? ""
        setSelectedType(nextType)
        setTypeError(undefined)
    }

    function handleUrlChange(value: string) {
        setUrlValue(value)
        if (urlError) setUrlError(validateUrlTemplate(value))
    }

    function handleSave() {
        const nextTypeError = selectedType ? undefined : "Choose a service type"
        const nextUrlError = validateUrlTemplate(urlValue)
        setUrlError(nextUrlError)
        setTypeError(nextTypeError)
        if (nextTypeError || nextUrlError) return

        if (!isEdit && Object.prototype.hasOwnProperty.call(overrides, selectedType)) {
            setTypeError("This service type already has an override — edit its row instead")
            return
        }
        onSave(selectedType, urlValue.trim())
        onClose()
    }

    const typeOptions = buildTypeOptions(overrides, isEdit ? initialKey : undefined, selectedType)

    return (
        <LocalDialogOverlay onClose={onClose}>
            <DialogShell title={dialogTitle} onClose={onClose}>
                <div className={cls.DialogFields}>
                    <p className={cls.HintText}>
                        Use <code>{"{{service}}"}</code>, <code>{"{{service_type}}"}</code> or{" "}
                        <code>{"{{container}}"}</code>. Paths starting with <code>/</code> resolve against the
                        linked Grafana; full <code>http(s)://</code> URLs are used as-is.
                    </p>
                    <div className={cls.FieldGroup}>
                        <span className={cls.FieldLabel}>Service type</span>
                        <Dropdown
                            options={typeOptions}
                            value={selectedType ? [selectedType] : []}
                            onChange={handleTypeChange}
                            placeholder="Select service type"
                            portal
                        />
                        {typeError && <span className={cls.ErrorText} role="alert">{typeError}</span>}
                    </div>
                    <Input
                        label="URL template"
                        inputValue={urlValue}
                        onChange={handleUrlChange}
                        placeholder="/d/dashboard/uid?var-service={{service}}"
                        error={urlError}
                    />
                    <div className={cls.ActionsRow}>
                        <Button variant="secondary" onClick={onClose}>Cancel</Button>
                        <Button variant="primary" onClick={handleSave} disabled={!selectedType}>
                            {isEdit ? "Save" : "Add"}
                        </Button>
                    </div>
                </div>
            </DialogShell>
        </LocalDialogOverlay>
    )
}

function buildTypeOptions(
    overrides: Record<string, string>,
    originalKey: string | undefined,
    currentType: string,
): {id: string; name: string}[] {
    const base = SERVICE_TYPE_OPTIONS.filter(
        (option) => option.id === currentType || option.id === originalKey ||
            !Object.prototype.hasOwnProperty.call(overrides, option.id),
    )
    if (currentType && !base.some((option) => option.id === currentType)) {
        return [...base, {id: currentType, name: serviceTypeLabel(currentType)}]
    }
    return base
}
