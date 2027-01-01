import {useState} from "react"
import {ConfirmDialog} from "@vervstack/chures"

import cls from "@/dialogs/PluginManageDialog/plugins/grafana/GrafanaPluginForm.module.css"
import {
    removeOverride,
    serviceTypeLabel,
    SERVICE_TYPE_OPTIONS,
    upsertOverride,
} from "@/dialogs/PluginManageDialog/plugins/grafana/processes/grafanaFormModel.ts"
import LocalDialogOverlay from "@/dialogs/PluginManageDialog/plugins/grafana/components/LocalDialogOverlay.tsx"
import OverrideEditorDialog from "@/dialogs/PluginManageDialog/plugins/grafana/components/OverrideEditorDialog.tsx"
import SimpleTable from "@/components/complex/SimpleTable/SimpleTable.tsx"

interface Props {
    title: string
    overrides: Record<string, string>
    onChange: (next: Record<string, string>) => void
}

export default function TemplateOverridesTable({title, overrides, onChange}: Props) {
    const [isAdding, setIsAdding] = useState(false)
    const [editingKey, setEditingKey] = useState<string | undefined>(undefined)
    const [deletingKey, setDeletingKey] = useState<string | null>(null)

    function openAdd() {
        setEditingKey(undefined)
        setIsAdding(true)
    }

    function openEdit(key: string) {
        setEditingKey(key)
        setIsAdding(true)
    }

    function closeEditor() {
        setIsAdding(false)
        setEditingKey(undefined)
    }

    function handleSave(key: string, url: string) {
        onChange(upsertOverride(overrides, editingKey, key, url))
    }

    function handleConfirmDelete() {
        if (deletingKey !== null) onChange(removeOverride(overrides, deletingKey))
    }

    const usedKeys = Object.keys(overrides)
    const firstFreeKey = SERVICE_TYPE_OPTIONS.find((option) => !usedKeys.includes(option.id))?.id ?? ""
    const entries = Object.entries(overrides).sort(([left], [right]) => left.localeCompare(right))

    const rows = entries.map(([key, url]) => ({
        key,
        cells: [
            <span key="type" className={cls.TypeCell}>
                <span>{serviceTypeLabel(key)}</span>
                <span className={cls.SubtleCode}>{key}</span>
            </span>,
            <span key="url" className={cls.UrlCell} title={url}>{url}</span>,
        ],
        actions: [
            {label: "Edit", icon: "", onClick: () => openEdit(key)},
            {label: "Delete", icon: "", danger: true, onClick: () => setDeletingKey(key)},
        ],
    }))

    return (
        <div className={cls.ListSection}>
            <SimpleTable
                columns={[{label: "Service type", width: "38%"}, {label: "URL template"}]}
                rows={rows}
                onAdd={openAdd}
                addLabel={`Add ${title} type override`}
                emptyText={`No ${title} overrides — the default URL applies to all service types.`}
                toolbarLeft={<span className={cls.TableToolbarLabel}>Per-type overrides ({entries.length})</span>}
            />
            {isAdding && (
                <OverrideEditorDialog
                    dialogTitle={editingKey !== undefined ? `Edit ${title} override` : `Add ${title} override`}
                    overrides={overrides}
                    initialKey={editingKey ?? firstFreeKey}
                    isEdit={editingKey !== undefined}
                    onSave={handleSave}
                    onClose={closeEditor}
                />
            )}
            {deletingKey !== null && (
                <LocalDialogOverlay onClose={() => setDeletingKey(null)}>
                    <div className={cls.ConfirmCard}>
                        <ConfirmDialog
                            danger
                            title={`Delete override for ${serviceTypeLabel(deletingKey)}?`}
                            message={`Services of type ${deletingKey} will fall back to the default URL template after you save settings.`}
                            confirmLabel="Delete"
                            onConfirm={handleConfirmDelete}
                            onClose={() => setDeletingKey(null)}
                        />
                    </div>
                </LocalDialogOverlay>
            )}
        </div>
    )
}
