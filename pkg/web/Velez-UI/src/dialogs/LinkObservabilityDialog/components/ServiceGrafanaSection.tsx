import {Dropdown} from "@vervstack/chures"

import cls from "@/dialogs/LinkObservabilityDialog/LinkObservabilityDialog.module.css"
import PingableUrlInput from "@/dialogs/PluginManageDialog/plugins/grafana/components/PingableUrlInput.tsx"
import Input from "@/components/base/Input.tsx"
import type {ServiceGrafanaSource} from "@/dialogs/LinkObservabilityDialog/processes/buildServiceObservabilityRequest.ts"

export interface ServiceGrafanaValues {
    source: ServiceGrafanaSource
    instanceServiceName: string
    externalUrl: string
    browserUrl: string
}

export interface ServiceGrafanaHandlers {
    onSourceChange: (source: ServiceGrafanaSource) => void
    onInstanceChange: (serviceName: string) => void
    onExternalUrlChange: (url: string) => void
    onBrowserUrlChange: (url: string) => void
}

interface Props {
    values: ServiceGrafanaValues
    handlers: ServiceGrafanaHandlers
    instances: {id: string; name: string}[]
    instancesLoading?: boolean
    pluginDefaultText: string
}

const GRAFANA_SOURCE_OPTIONS = [
    {id: "plugin-default", name: "Use plugin default"},
    {id: "instance", name: "Link Grafana deployed in Velez"},
    {id: "external", name: "External Grafana URL"},
]

export default function ServiceGrafanaSection({values, handlers, instances, instancesLoading, pluginDefaultText}: Props) {
    function handleSourceChange(value: string[]) {
        const picked = value[0]
        if (picked === "plugin-default" || picked === "instance" || picked === "external") handlers.onSourceChange(picked)
    }

    function handleInstanceChange(value: string[]) {
        handlers.onInstanceChange(value[0] ?? "")
    }

    function handleBrowserChange(value: string) {
        handlers.onBrowserUrlChange(value)
    }

    const {source, instanceServiceName, externalUrl, browserUrl} = values
    const instanceOptions = instanceServiceName && !instances.some((option) => option.id === instanceServiceName)
        ? [...instances, {id: instanceServiceName, name: instanceServiceName}]
        : instances

    return (
        <section className={cls.Section}>
            <h3 className={cls.SectionTitle}>Grafana for this service</h3>
            <div className={cls.StatusLine}>{pluginDefaultText}</div>
            <Dropdown
                options={GRAFANA_SOURCE_OPTIONS}
                value={[source]}
                onChange={handleSourceChange}
                placeholder="Select Grafana source"
                portal
            />
            {source === "instance" && (
                <div className={cls.FieldGroup}>
                    <Dropdown
                        label="Grafana instance"
                        options={instanceOptions}
                        value={instanceServiceName ? [instanceServiceName] : []}
                        onChange={handleInstanceChange}
                        placeholder="Select a Velez Grafana instance"
                        isLoading={instancesLoading}
                        emptyHint="No Grafana instances found"
                        portal
                    />
                    {!instancesLoading && instances.length === 0 && (
                        <p className={cls.HintText}>
                            No Grafana instances in Velez yet — deploy a Grafana stack from the Grafana plugin or use External Grafana URL.
                        </p>
                    )}
                </div>
            )}
            {source === "external" && (
                <PingableUrlInput
                    url={externalUrl}
                    onChange={handlers.onExternalUrlChange}
                    kind="grafana"
                    label="External Grafana URL"
                    placeholder="https://grafana.example.com"
                />
            )}
            {source !== "plugin-default" && (
                <Input
                    label="Browser URL override (optional)"
                    inputValue={browserUrl}
                    onChange={handleBrowserChange}
                    placeholder="https://grafana.example.com — optional browser-facing URL"
                    hint="Overrides the URL opened in your browser for this service. Leave blank to use the Grafana published or external URL."
                />
            )}
        </section>
    )
}
