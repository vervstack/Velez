import {useState} from "react"
import {ConfirmDialog} from "@vervstack/chures"

import cls from "@/dialogs/PluginManageDialog/plugins/grafana/GrafanaPluginForm.module.css"
import {removeListItem, upsertListItem} from "@/dialogs/PluginManageDialog/plugins/grafana/processes/grafanaFormModel.ts"
import LocalDialogOverlay from "@/dialogs/PluginManageDialog/plugins/grafana/components/LocalDialogOverlay.tsx"
import StringEntryEditorDialog from "@/dialogs/PluginManageDialog/plugins/grafana/components/StringEntryEditorDialog.tsx"
import SimpleTable from "@/components/complex/SimpleTable/SimpleTable.tsx"

interface Props {
    title: string
    items: string[]
    onChange: (next: string[]) => void
    emptyText?: string
    addLabel?: string
}

export default function StringListTable({title, items, onChange, emptyText, addLabel}: Props) {
    const [editingOriginal, setEditingOriginal] = useState<string | undefined>(undefined)
    const [isAdding, setIsAdding] = useState(false)
    const [deleting, setDeleting] = useState<string | null>(null)

    function openAdd() {
        setEditingOriginal(undefined)
        setIsAdding(true)
    }

    function openEdit(item: string) {
        setEditingOriginal(item)
        setIsAdding(true)
    }

    function closeEditor() {
        setIsAdding(false)
        setEditingOriginal(undefined)
    }

    function handleSaveValue(normalizedValue: string) {
        onChange(upsertListItem(items, normalizedValue, editingOriginal))
    }

    function handleConfirmDelete() {
        if (deleting !== null) onChange(removeListItem(items, deleting))
    }

    const rows = items.map((item) => ({
        key: item,
        cells: [<code key="value" className={cls.MonoCode}>{item}</code>],
        actions: [
            {label: "Edit", icon: "", onClick: () => openEdit(item)},
            {label: "Delete", icon: "", danger: true, onClick: () => setDeleting(item)},
        ],
    }))
    const otherItems = items.filter((item) => item !== editingOriginal)

    return (
        <div className={cls.ListSection}>
            <SimpleTable
                columns={[{label: "Exact service or container name"}]}
                rows={rows}
                onAdd={openAdd}
                addLabel={addLabel ?? `Add to ${title}`}
                emptyText={emptyText ?? "No entries yet."}
                toolbarLeft={<span className={cls.TableToolbarLabel}>{title}</span>}
            />
            {isAdding && (
                <StringEntryEditorDialog
                    listTitle={title}
                    initialValue={editingOriginal ?? ""}
                    otherItems={otherItems}
                    onSave={handleSaveValue}
                    onClose={closeEditor}
                />
            )}
            {deleting !== null && (
                <LocalDialogOverlay onClose={() => setDeleting(null)}>
                    <div className={cls.ConfirmCard}>
                        <ConfirmDialog
                            danger
                            title={`Remove ${deleting}?`}
                            message={`Remove "${deleting}" from ${title}? Changes take effect after you save settings.`}
                            confirmLabel="Delete"
                            onConfirm={handleConfirmDelete}
                            onClose={() => setDeleting(null)}
                        />
                    </div>
                </LocalDialogOverlay>
            )}
        </div>
    )
}
