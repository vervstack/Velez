import {afterEach, beforeEach, describe, expect, it, vi} from "vitest"
import {fireEvent, render, screen} from "@testing-library/react"

import type {DockerContainer} from "@/app/api/velez"
import {openOnboardDialog} from "@/dialogs/CreateServiceDialog/openOnboardDialog.tsx"
import {useOnboardingNetworkLookup} from "@/processes/onboarding/useOnboardingNetworkLookup.ts"
import NetworkGroup from "@/pages/services/parts/NetworkGroup/NetworkGroup.tsx"

vi.mock("@/dialogs/CreateServiceDialog/openOnboardDialog.tsx", () => ({openOnboardDialog: vi.fn()}))
vi.mock("@/processes/onboarding/useOnboardingNetworkLookup.ts", () => ({useOnboardingNetworkLookup: vi.fn()}))

beforeEach(() => {
    vi.mocked(useOnboardingNetworkLookup).mockReturnValue({
        candidateFor: () => undefined, sidecarNamesFor: () => [], sidecarContainersFor: () => [],
        networkOwnerNameFor: () => undefined,
    })
})

function renderGroup(root: DockerContainer, members: DockerContainer[]) {
    render(<NetworkGroup root={root} members={members} onOpen={vi.fn()} onFilterByService={vi.fn()}/>)
}

afterEach(() => {
    vi.clearAllMocks()
})

describe("NetworkGroup", () => {
    it("shows the shared network caption", () => {
        renderGroup({id: "root", name: "vpn"}, [{id: "s1", name: "app"}])

        expect(screen.getByText("Shared network")).toBeInTheDocument()
    })

    it("shows the root network names in the caption", () => {
        renderGroup(
            {id: "root", name: "vpn", networks: [{networkName: "bridge"}, {networkName: "backend"}]},
            [{id: "s1", name: "app"}],
        )

        expect(screen.getByText("Shared network: bridge, backend")).toBeInTheDocument()
    })

    it("offers no group Onboard when containers are not candidates", () => {
        renderGroup({id: "root", name: "vpn"}, [{id: "s1", name: "app"}])
        expect(screen.queryByRole("button", {name: "Onboard"})).not.toBeInTheDocument()
    })

    it("opens the full onboarding wizard from the root card", () => {
        const candidate = {containerId: "root", serviceType: "couchdb", environment: "production"}
        vi.mocked(useOnboardingNetworkLookup).mockReturnValue({
            candidateFor: id => id === "root" ? candidate : undefined,
            sidecarNamesFor: () => [], sidecarContainersFor: () => [], networkOwnerNameFor: () => undefined,
        })
        renderGroup({id: "root", name: "couchdb"}, [{id: "s1", name: "app"}])
        fireEvent.click(screen.getByRole("button", {name: "Onboard"}))
        expect(openOnboardDialog).toHaveBeenCalledWith(
            expect.objectContaining({id: "root"}), [], "production",
        )
    })
})
