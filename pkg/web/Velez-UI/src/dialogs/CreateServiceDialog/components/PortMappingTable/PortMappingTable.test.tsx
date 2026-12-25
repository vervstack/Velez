import {screen, waitFor} from "@testing-library/react"
import {describe, expect, it, vi} from "vitest"

import PortMappingTable from "@/dialogs/CreateServiceDialog/components/PortMappingTable/PortMappingTable.tsx"
import {portMappingRowsOf} from "@/dialogs/CreateServiceDialog/processes/portMapping.ts"
import {renderWithPortQueries} from "@/testing/renderWithPortQueries.tsx"

describe("PortMappingTable", () => {
    it("reports an unavailable host port with its row index", async () => {
        const onPortValidityChange = vi.fn()
        const rows = portMappingRowsOf({ports: [{servicePortNumber: 80, exposedTo: 8080}]})
        rows[0].newHost = "0"
        renderWithPortQueries(<PortMappingTable rows={rows} hasVolumes={false} isInvalid={false}
            onRowsChange={vi.fn()} onPortValidityChange={onPortValidityChange}/>)
        expect(screen.getByText("Port 0 is outside this node's allowed pool")).toBeInTheDocument()
        await waitFor(() => expect(onPortValidityChange).toHaveBeenCalledWith(0, "0", false))
    })

    it("lets the user turn off exporting a port", () => {
        const onRowsChange = vi.fn()
        const rows = portMappingRowsOf({ports: [{servicePortNumber: 5984, exposedTo: 5984}]})
        renderWithPortQueries(<PortMappingTable rows={rows} hasVolumes={false} isInvalid={false}
            onRowsChange={onRowsChange} onPortValidityChange={vi.fn()}/>)

        const checkbox = screen.getByRole("checkbox")
        expect(checkbox).toBeChecked()
        checkbox.click()

        expect(onRowsChange).toHaveBeenCalledWith([{...rows[0], isExported: false}])
    })
})
