import {Dropdown, SegmentedControl} from "@vervstack/chures"

import cls from "@/dialogs/PluginManageDialog/plugins/grafana/GrafanaPluginForm.module.css"
import PingableUrlInput from "@/dialogs/PluginManageDialog/plugins/grafana/components/PingableUrlInput.tsx"
import type {
    ToolLinkDraft,
    ToolLinkSource,
} from "@/dialogs/PluginManageDialog/plugins/grafana/processes/grafanaFormModel.ts"
import Input from "@/components/base/Input.tsx"

export interface InstancePickerOption {
    id: string
    name: string
}

interface Props {
    draft: ToolLinkDraft
    onChange: (next: ToolLinkDraft) => void
    instances: InstancePickerOption[]
    instancesLoading?: boolean
    allowNone?: boolean
    kind: string
    instanceLabel?: string
    urlPlaceholder?: string
    externalUrlError?: string
    showBrowserUrl?: boolean
}

const BACKEND_SOURCE_OPTIONS = [
    {id: "none", name: "Not linked"},
    {id: "instance", name: "Velez instance"},
    {id: "external", name: "External URL"},
]

export default function ToolLinkFields(props: Props) {
    const {draft, onChange, instances, instancesLoading, allowNone, kind} = props
    const {
        instanceLabel = "Velez instance",
        urlPlaceholder,
        externalUrlError,
        showBrowserUrl = false,
    } = props
    function handleSegmentChange(value: string) {
        const source: ToolLinkSource = value === "external" ? "external" : "instance"
        onChange({...draft, source})
    }

    function handleSourceDropdownChange(value: string[]) {
        const picked = value[0] as ToolLinkSource | undefined
        if (picked === "none" || picked === "instance" || picked === "external") {
            onChange({...draft, source: picked})
        }
    }

    function handleInstanceChange(value: string[]) {
        onChange({...draft, serviceName: value[0] ?? ""})
    }

    function handleExternalUrlChange(value: string) {
        onChange({...draft, externalUrl: value})
    }

    function handleBrowserUrlChange(value: string) {
        onChange({...draft, browserUrl: value})
    }

    const instanceOptions = draft.serviceName && !instances.some((item) => item.id === draft.serviceName)
        ? [...instances, {id: draft.serviceName, name: draft.serviceName}]
        : instances

    return (
        <div className={cls.LinkEditor}>
            {allowNone ? (
                <div className={cls.FieldGroup}>
                    <span className={cls.FieldLabel}>Link source</span>
                    <Dropdown
                        options={BACKEND_SOURCE_OPTIONS}
                        value={[draft.source]}
                        onChange={handleSourceDropdownChange}
                        placeholder="Select link source"
                        portal
                    />
                </div>
            ) : (
                <SegmentedControl
                    options={[
                        {value: "instance", content: "Velez instance"},
                        {value: "external", content: "External URL"},
                    ]}
                    value={draft.source === "external" ? "external" : "instance"}
                    onChange={handleSegmentChange}
                />
            )}

            {draft.source === "instance" && (
                <div className={cls.FieldGroup}>
                    <Dropdown
                        label={instanceLabel}
                        options={instanceOptions}
                        value={draft.serviceName ? [draft.serviceName] : []}
                        onChange={handleInstanceChange}
                        placeholder="Select a Velez instance"
                        isLoading={instancesLoading}
                        emptyHint="No instances found"
                        portal
                    />
                    {!instancesLoading && instances.length === 0 && (
                        <p className={cls.EmptyHint}>
                            No instances deployed in Velez yet — deploy one below or switch to External URL.
                        </p>
                    )}
                </div>
            )}

            {draft.source === "external" && (
                <PingableUrlInput
                    url={draft.externalUrl}
                    onChange={handleExternalUrlChange}
                    kind={kind}
                    placeholder={urlPlaceholder}
                    externalError={externalUrlError}
                />
            )}

            {showBrowserUrl && draft.source !== "none" && (
                <Input
                    label="Browser URL override (optional)"
                    inputValue={draft.browserUrl}
                    onChange={handleBrowserUrlChange}
                    placeholder="https://grafana.example.com — defaults to linked Grafana URL"
                    hint="Used for links opened in your browser when Grafana is behind a domain or WebServer proxy. Leave blank to use the published or external URL."
                />
            )}
        </div>
    )
}
