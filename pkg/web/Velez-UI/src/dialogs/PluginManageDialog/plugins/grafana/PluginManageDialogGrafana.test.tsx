import {render, screen} from "@testing-library/react"
import {describe, expect, it, vi} from "vitest"

import PluginManageDialog from "@/dialogs/PluginManageDialog/PluginManageDialog.tsx"
import {VervPluginState, VervPluginType} from "@/processes/api/observability.ts"

const mocks = vi.hoisted(() => ({
    plugins: [{type: "grafana", title: "grafana", serviceName: "", state: "disabled"}],
}))

vi.mock("@/processes/queries/control_plane.ts", () => ({
    ListPluginsQuery: () => ({data: mocks.plugins, isLoading: false}),
}))

vi.mock("@/dialogs/PluginManageDialog/plugins/grafana/GrafanaPluginForm.tsx", () => ({
    default: () => <div className="stubGrafanaForm" data-testid="grafana-plugin-form"/>,
}))

describe("PluginManageDialog grafana mapping", () => {
    it("renders GrafanaPluginForm and Linked/Not linked status for grafana plugin type", () => {
        mocks.plugins = [{type: VervPluginType.grafana, title: "grafana", serviceName: "", state: VervPluginState.disabled}]
        const {unmount} = render(<PluginManageDialog pluginType={VervPluginType.grafana}/>)
        expect(screen.getByText("Manage Grafana")).toBeTruthy()
        expect(screen.getByText("Not linked")).toBeTruthy()
        expect(screen.getByTestId("grafana-plugin-form")).toBeTruthy()
        unmount()

        mocks.plugins = [{type: VervPluginType.grafana, title: "grafana", serviceName: "grafana_main", state: VervPluginState.running}]
        render(<PluginManageDialog pluginType={VervPluginType.grafana}/>)
        expect(screen.getByText("Linked")).toBeTruthy()
    })
})
