import {beforeEach, describe, expect, it, vi} from "vitest"
import {render, screen} from "@testing-library/react"

import RootChangeWarning from "@/dialogs/CreateServiceDialog/components/RootChangeWarning/RootChangeWarning.tsx"
import {IsStatefullModeEnabled} from "@/processes/queries/control_plane.ts"

vi.mock("@/processes/queries/control_plane.ts", () => ({IsStatefullModeEnabled: vi.fn()}))

describe("RootChangeWarning", () => {
    beforeEach(() => {
        vi.mocked(IsStatefullModeEnabled).mockReturnValue(false)
    })

    it("shows the lead and the switch message when visible", () => {
        render(<RootChangeWarning isVisible oldRootName="app" newRootName="vpn"/>)

        const status = screen.getByRole("status")
        expect(status).toHaveTextContent("Network root changes")
        expect(status).toHaveTextContent("vpn becomes the network root and app rejoins its network as a sidecar.")
    })

    it("is hidden from the accessibility tree when not visible", () => {
        render(<RootChangeWarning isVisible={false} oldRootName="app" newRootName="vpn"/>)

        expect(screen.queryByRole("status")).not.toBeInTheDocument()
    })

    it("adds the cluster mode sentence in cluster mode", () => {
        vi.mocked(IsStatefullModeEnabled).mockReturnValue(true)

        render(<RootChangeWarning isVisible oldRootName="app" newRootName="vpn"/>)

        expect(screen.getByRole("status")).toHaveTextContent("In cluster mode the containers are recreated too")
    })
    it("shows the Tailscale warning when a sidecar becomes root", () => {
        render(<RootChangeWarning isVisible isTailscaleSidecar oldRootName="app" newRootName="vpn"/>)

        expect(screen.getByText("Tailscale root switch")).toBeInTheDocument()
    })

    it("hides the Tailscale warning when the root is unchanged or the candidate is not a Tailscale sidecar", () => {
        const {rerender} = render(
            <RootChangeWarning isVisible={false} isTailscaleSidecar oldRootName="app" newRootName="vpn"/>,
        )
        expect(screen.queryByText("Tailscale root switch")).not.toBeInTheDocument()
        rerender(<RootChangeWarning isVisible oldRootName="app" newRootName="vpn"/>)
        expect(screen.queryByText("Tailscale root switch")).not.toBeInTheDocument()
    })

})
