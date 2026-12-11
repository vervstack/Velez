import {fireEvent, screen} from "@testing-library/react"
import {describe, expect, it, vi} from "vitest"

import WebServerScreen from "@/dialogs/CreateServiceDialog/screens/WebServerScreen/WebServerScreen.tsx"
import {renderWithPortQueries} from "@/testing/renderWithPortQueries.tsx"

vi.mock("@/app/hooks/dialog/Dialog.tsx", () => ({useDialog: () => ({CloseDialog: vi.fn()})}))
vi.mock("@/app/hooks/toaster/Toaster.ts", () => ({useToaster: () => ({catchGrpc: vi.fn()})}))
vi.mock("@/processes/queries/control_plane.ts", () => ({
    ListEnvironmentsQuery: () => ({data: {environments: []}}),
}))
vi.mock("@/processes/queries/webserver.ts", () => ({
    useCreateWebServerMutation: () => ({mutateAsync: vi.fn()}), WEB_SERVERS_QUERY_KEY: ["webservers"],
}))

describe("WebServerScreen", () => {
    it("blocks creation when a host port is outside the pool", () => {
        renderWithPortQueries(<WebServerScreen onBusyChange={vi.fn()}/>)
        fireEvent.change(screen.getByText("Name").previousElementSibling as HTMLInputElement,
            {target: {value: "web"}})
        fireEvent.change(screen.getByRole("textbox", {name: "HTTP port"}), {target: {value: "0"}})
        expect(screen.getByText("Port 0 is outside this node's allowed pool")).toBeInTheDocument()
        expect(screen.getByRole("button", {name: "Create"})).toBeDisabled()
    })
})
