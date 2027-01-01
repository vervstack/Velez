import cls from "@/dialogs/PluginManageDialog/plugins/grafana/GrafanaPluginForm.module.css"
import ToolLinkFields from "@/dialogs/PluginManageDialog/plugins/grafana/components/ToolLinkFields.tsx"
import type {InstancePickerOption} from "@/dialogs/PluginManageDialog/plugins/grafana/components/ToolLinkFields.tsx"
import type {ToolLinkDraft} from "@/dialogs/PluginManageDialog/plugins/grafana/processes/grafanaFormModel.ts"

interface Props {
    title: string
    draft: ToolLinkDraft
    onChange: (next: ToolLinkDraft) => void
    instances: InstancePickerOption[]
    instancesLoading?: boolean
    instanceLabel: string
    kind: string
    urlPlaceholder: string
}

export default function BackendLinkCard(props: Props) {
    const {title, draft, onChange, instances, instancesLoading} = props
    return (
        <div className={cls.BackendCard}>
            <span className={cls.FieldLabel}>{title}</span>
            <ToolLinkFields
                draft={draft}
                onChange={onChange}
                instances={instances}
                instancesLoading={instancesLoading}
                allowNone
                kind={props.kind}
                instanceLabel={props.instanceLabel}
                urlPlaceholder={props.urlPlaceholder}
            />
        </div>
    )
}
