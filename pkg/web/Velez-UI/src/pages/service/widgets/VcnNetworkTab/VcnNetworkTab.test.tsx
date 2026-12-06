import {describe, expect, it, vi} from "vitest"
import {render, screen} from "@testing-library/react"

import VcnNetworkTab from "@/pages/service/widgets/VcnNetworkTab/VcnNetworkTab.tsx"

vi.mock("@/processes/queries/vcn.ts", () => ({
    useVcnNetworkQuery: () => ({data: {peers: [], apiKeys: []}, isLoading: false, isError: false}),
}))
vi.mock("@/pages/vcn/components/VcnUsers/VcnUsers.tsx", () => ({default: () => <div>Users management</div>}))
vi.mock("@/pages/vcn/components/VcnPeers/VcnPeers.tsx", () => ({default: () => <div>Peers management</div>}))
vi.mock("@/pages/vcn/components/VcnApiKeys/VcnApiKeys.tsx", () => ({default: () => <div>API keys management</div>}))
vi.mock("@/pages/vcn/components/VcnRoutes/VcnRoutes.tsx", () => ({default: () => <div>Routes management</div>}))
vi.mock("@/pages/vcn/components/VcnPreauthKeys/VcnPreauthKeys.tsx", () => ({default: () => <div>Preauth keys management</div>}))

describe("VcnNetworkTab", () => {
    it.each([
        ["users", "Users management"],
        ["peers", "Peers management"],
        ["api-keys", "API keys management"],
        ["routes", "Routes management"],
        ["preauth-keys", "Preauth keys management"],
    ] as const)("shows %s management without a collapsible section", (tab, text) => {
        render(<VcnNetworkTab networkId="network-1" tab={tab}/>)
        expect(screen.getAllByText(text)).toHaveLength(1)
        expect(screen.queryByRole("button")).toBeNull()
    })
})
