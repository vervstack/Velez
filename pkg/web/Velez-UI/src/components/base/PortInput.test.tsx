import {QueryClient, QueryClientProvider} from "@tanstack/react-query"
import {fireEvent, render, screen, waitFor} from "@testing-library/react"
import {describe, expect, it, vi} from "vitest"

import PortInput from "@/components/base/PortInput.tsx"
import {checkPortAvailability} from "@/processes/queries/portAvailability.ts"

vi.mock("@/processes/queries/portAvailability.ts", () => ({checkPortAvailability: vi.fn()}))

function renderInput(value: number | null, onValidityChange = vi.fn()) {
    const client = new QueryClient({defaultOptions: {queries: {retry: false, staleTime: Infinity}}})
    client.setQueryData(["version"], {availablePorts: ["1024:65535"]})
    const onChange = vi.fn()
    render(<QueryClientProvider client={client}>
        <PortInput label="Port" value={value} onChange={onChange} onValidityChange={onValidityChange}/>
    </QueryClientProvider>)
    return {onChange, onValidityChange}
}

describe("PortInput", () => {
    it("accepts an empty automatic assignment", () => {
        const {onValidityChange} = renderInput(null)
        expect(onValidityChange).toHaveBeenLastCalledWith(true)
    })

    it("rejects a port outside the pool without checking occupancy", () => {
        const {onValidityChange} = renderInput(80)
        expect(screen.getByText("Port 80 is outside this node's allowed pool")).toBeInTheDocument()
        expect(screen.getByRole("alert")).toHaveTextContent("Port 80 is outside this node's allowed pool")
        expect(screen.getByRole("textbox", {name: "Port"})).toHaveAttribute("aria-invalid", "true")
        expect(onValidityChange).toHaveBeenLastCalledWith(false)
    })

    it("reports an occupied port and blocks the form", async () => {
        vi.mocked(checkPortAvailability).mockResolvedValue({available: false, reason: "already occupied"})
        const {onValidityChange} = renderInput(5432)
        expect(await screen.findByText("Port 5432 is already occupied")).toBeInTheDocument()
        expect(onValidityChange).toHaveBeenLastCalledWith(false)
    })

    it("allows a checked free port and reports changes", async () => {
        vi.mocked(checkPortAvailability).mockResolvedValue({available: true})
        const {onChange, onValidityChange} = renderInput(5433)
        await waitFor(() => expect(onValidityChange).toHaveBeenLastCalledWith(true))
        fireEvent.change(screen.getByRole("textbox", {name: "Port"}), {target: {value: "5434"}})
        expect(onChange).toHaveBeenCalledWith(5434)
    })
    it("debounces changed ports before checking availability", async () => {
        vi.mocked(checkPortAvailability).mockClear().mockResolvedValue({available: true})
        const client = new QueryClient({defaultOptions: {queries: {retry: false, staleTime: Infinity}}})
        client.setQueryData(["version"], {availablePorts: ["1024:65535"]})
        const {rerender} = render(<QueryClientProvider client={client}>
            <PortInput label="Port" value={null} onChange={vi.fn()}/>
        </QueryClientProvider>)
        rerender(<QueryClientProvider client={client}>
            <PortInput label="Port" value={5435} onChange={vi.fn()}/>
        </QueryClientProvider>)
        expect(checkPortAvailability).not.toHaveBeenCalled()
        await waitFor(() => expect(checkPortAvailability).toHaveBeenCalledWith(5435))
    })

    it("allows the current container's port when it is already occupied", async () => {
        vi.mocked(checkPortAvailability).mockResolvedValue({available: false, reason: "already occupied"})
        const client = new QueryClient({defaultOptions: {queries: {retry: false, staleTime: Infinity}}})
        client.setQueryData(["version"], {availablePorts: ["1024:65535"]})
        const onValidityChange = vi.fn()
        render(<QueryClientProvider client={client}>
            <PortInput label="Port" value={5436} onChange={vi.fn()} isCurrentPort
                onValidityChange={onValidityChange}/>
        </QueryClientProvider>)
        await waitFor(() => expect(onValidityChange).toHaveBeenLastCalledWith(true))
        expect(screen.queryByText("Port 5436 is already occupied")).not.toBeInTheDocument()
    })

})
