import {QueryClient, QueryClientProvider} from "@tanstack/react-query"
import {render, screen} from "@testing-library/react"
import {describe, expect, it, vi} from "vitest"

import PortExposure from "@/widgets/PortExposure/PortExposure.tsx"

function renderExposure(isExposed: boolean, value: string) {
    const client = new QueryClient({defaultOptions: {queries: {staleTime: Infinity, retry: false}}})
    client.setQueryData(["version"], {availablePorts: ["1024:65535"]})
    client.setQueryData(["portAvailability", 5432], {available: true})
    return render(<QueryClientProvider client={client}>
        <PortExposure isExposed={isExposed} value={value} onExposureChange={vi.fn()} onValueChange={vi.fn()}/>
    </QueryClientProvider>)
}

describe("PortExposure", () => {
    it("keeps the input disabled and hidden when exposure is off", () => {
        renderExposure(false, "5432")
        expect(screen.queryByRole("textbox", {name: "Port"})).not.toBeInTheDocument()
    })

    it("shows automatic assignment when empty", () => {
        renderExposure(true, "")
        expect(screen.getByPlaceholderText("Automatically assigned")).toBeInTheDocument()
    })

    it("shows an error for a port outside the pool", () => {
        renderExposure(true, "80")
        expect(screen.getByText("Port 80 is outside this node's allowed pool")).toBeInTheDocument()
    })
})
