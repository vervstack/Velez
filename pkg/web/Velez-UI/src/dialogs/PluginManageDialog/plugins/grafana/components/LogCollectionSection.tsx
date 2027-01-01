import {Toggle} from "@vervstack/chures"

import cls from "@/dialogs/PluginManageDialog/plugins/grafana/GrafanaPluginForm.module.css"
import type {GrafanaFormDraft} from "@/dialogs/PluginManageDialog/plugins/grafana/processes/grafanaFormModel.ts"
import StringListTable from "@/dialogs/PluginManageDialog/plugins/grafana/components/StringListTable.tsx"

interface Props {
    policy: Pick<GrafanaFormDraft, "scrapeByDefault" | "allow" | "deny">
    onPatch: (patch: Partial<GrafanaFormDraft>) => void
}

export default function LogCollectionSection({policy, onPatch}: Props) {
    function handleScrapeByDefaultChange(scrapeByDefault: boolean) {
        onPatch({scrapeByDefault})
    }

    function handleAllowChange(allow: string[]) {
        onPatch({allow})
    }

    function handleDenyChange(deny: string[]) {
        onPatch({deny})
    }

    return (
        <section className={cls.Section}>
            <div className={cls.SectionHeader}>
                <h3 className={cls.SectionTitle}>Log collection (Alloy)</h3>
            </div>
            <p className={cls.HintText}>
                Configures only Velez-managed Alloy collectors (not external Promtail or your own external Alloy).
                Default scrapes all container logs.
            </p>
            <div className={cls.ToggleRow}>
                <Toggle
                    label="Scrape newly created and unlisted containers by default"
                    checked={policy.scrapeByDefault}
                    onChange={handleScrapeByDefaultChange}
                />
                <p className={cls.HintText}>
                    Exact decision order: Deny list → not scraped; Allow list → scraped; otherwise the default above.
                    Entries match exact Verv service names (e.g. <code>pgaas_main</code>) or container names.
                    When off, only Allow-listed containers are scraped. Changes apply via Alloy reload without
                    restarting services.
                </p>
            </div>
            <StringListTable
                title="Allow"
                items={policy.allow}
                onChange={handleAllowChange}
                emptyText="No Allow entries yet."
                addLabel="Add to Allow"
            />
            <StringListTable
                title="Deny"
                items={policy.deny}
                onChange={handleDenyChange}
                emptyText="No Deny entries — nothing is explicitly banned."
                addLabel="Add to Deny"
            />
        </section>
    )
}
