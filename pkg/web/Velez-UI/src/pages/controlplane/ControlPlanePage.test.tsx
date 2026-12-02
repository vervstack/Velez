import {render, screen} from "@testing-library/react"
import {MemoryRouter} from "react-router-dom"
import {it, expect, vi} from "vitest"

import {VervPluginState, VervPluginType} from "@/app/api/velez"
import {VervPlugin} from "@/model/services/VervPlugins"
import ControlPlanePage from "@/pages/controlplane/ControlPlanePage"
import {ListNodesQuery, ListPluginsQuery} from "@/processes/queries/control_plane"

vi.mock("@/processes/queries/control_plane", () => ({
    ListNodesQuery: vi.fn(),
    ListPluginsQuery: vi.fn(),
    NodeHardwareQuery: vi.fn(),
}))

type NodesQuery = ReturnType<typeof ListNodesQuery>
type PluginsQuery = ReturnType<typeof ListPluginsQuery>

function renderPage(plugins: VervPlugin[]) {
    const nodes = [{id: "node-1", name: "node-1"}]
    vi.mocked(ListNodesQuery).mockReturnValue({data: {nodes}} as Partial<NodesQuery> as NodesQuery)
    vi.mocked(ListPluginsQuery).mockReturnValue({data: plugins} as Partial<PluginsQuery> as PluginsQuery)

    render(
        <MemoryRouter>
            <ControlPlanePage/>
        </MemoryRouter>,
    )
}

it.each([VervPluginState.running, VervPluginState.disabled])(
    "hides the Headscale row and node badge when a legacy record is %s",
    (state) => {
        const headscale = new VervPlugin(VervPluginType.headscale, "headscale")
        headscale.state = state
        headscale.nodeIds = ["node-1"]
        const makosh = new VervPlugin(VervPluginType.makosh, "makosh")
        makosh.state = VervPluginState.running
        makosh.nodeIds = ["node-1"]

        renderPage([headscale, makosh])

        expect(screen.getByText("Makosh")).toBeInTheDocument()
        expect(screen.getByRole("img", {name: "Makosh"})).toBeInTheDocument()
        expect(screen.queryByText("Headscale")).not.toBeInTheDocument()
        expect(screen.queryByRole("img", {name: "Headscale"})).not.toBeInTheDocument()
        expect(screen.getAllByRole("button", {name: "Open service"})).toHaveLength(1)
        expect(screen.queryByRole("button", {name: "Manage"})).not.toBeInTheDocument()
    },
)
