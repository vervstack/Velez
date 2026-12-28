import {fireEvent, render, screen} from "@testing-library/react"
import {MemoryRouter} from "react-router-dom"
import {afterEach, it, expect, vi} from "vitest"

import {NodeBaseInfo, NodeStatus, VervPluginState, VervPluginType} from "@/app/api/velez"
import {VervPlugin} from "@/model/services/VervPlugins"
import {useDialog} from "@/app/hooks/dialog/Dialog"
import ControlPlanePage from "@/pages/controlplane/ControlPlanePage"
import {IsStatefullModeEnabled, ListNodesQuery, ListPluginsQuery} from "@/processes/queries/control_plane"
import {openStatefullPgDialog} from "@/dialogs/PluginManageDialog/plugins/openStatefullPgDialog"

vi.mock("@/components/node/NodeResourcesGrid", () => ({default: () => null}))

vi.mock("@/processes/queries/control_plane", () => ({
    ListNodesQuery: vi.fn(),
    ListPluginsQuery: vi.fn(),
    NodeHardwareQuery: vi.fn(),
    IsStatefullModeEnabled: vi.fn(() => false),
}))

vi.mock("@/dialogs/PluginManageDialog/plugins/openStatefullPgDialog", () => ({
    openStatefullPgDialog: vi.fn(() => Promise.resolve()),
}))

type NodesQuery = ReturnType<typeof ListNodesQuery>
type PluginsQuery = ReturnType<typeof ListPluginsQuery>

function renderPage(plugins: VervPlugin[], options?: {isClusterMode?: boolean, nodes?: NodeBaseInfo[]}) {
    const nodes = options?.nodes ?? [{id: "node-1", name: "node-1", status: NodeStatus.NodeStatus_Online}]
    vi.mocked(ListNodesQuery).mockReturnValue({data: {nodes}} as Partial<NodesQuery> as NodesQuery)
    vi.mocked(ListPluginsQuery).mockReturnValue({data: plugins} as Partial<PluginsQuery> as PluginsQuery)
    vi.mocked(IsStatefullModeEnabled).mockReturnValue(options?.isClusterMode ?? false)

    return render(
        <MemoryRouter>
            <ControlPlanePage/>
        </MemoryRouter>,
    )
}

afterEach(() => {
    useDialog.getState().CloseDialog()
    vi.clearAllMocks()
})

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

it("covers the 2x2 node stats with a cluster lock in single-node mode and opens setup from it", () => {
    renderPage([])

    expect(screen.getByText("Cluster statistics")).toBeInTheDocument()
    expect(screen.queryByText("Self redeploy")).not.toBeInTheDocument()
    expect(screen.queryByText("Nodes")).not.toBeInTheDocument()
    expect(screen.getByText("Node Health")).toBeInTheDocument()

    fireEvent.click(screen.getByRole("button", {name: "Setup cluster"}))
    expect(openStatefullPgDialog).toHaveBeenCalledTimes(1)
    expect(vi.mocked(openStatefullPgDialog).mock.calls[0][0].type).toBe(VervPluginType.statefull_pg)
})

it("omits the cluster lock overlay in cluster mode", () => {
    renderPage([], {isClusterMode: true})

    expect(screen.queryByText("Cluster statistics")).not.toBeInTheDocument()
    expect(screen.queryByRole("button", {name: "Setup cluster"})).not.toBeInTheDocument()
})

it("renders a Redeploy button on every node card (also with multiple nodes) that opens the redeploy dialog", () => {
    renderPage([], {
        isClusterMode: true,
        nodes: [
            {id: "node-1", name: "node-1", status: NodeStatus.NodeStatus_Online},
            {id: "node-2", name: "node-2", status: NodeStatus.NodeStatus_Online},
        ],
    })

    const redeployButtons = screen.getAllByRole("button", {name: "Redeploy"})
    expect(redeployButtons).toHaveLength(2)

    fireEvent.click(redeployButtons[0])
    expect(useDialog.getState().children).toHaveLength(1)
})
