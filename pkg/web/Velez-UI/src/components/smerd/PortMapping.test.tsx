import {screen, waitFor} from "@testing-library/react"
import {describe, expect, it, vi} from "vitest"

import PortMapping from "@/components/smerd/PortMapping.tsx"
import {renderWithPortQueries} from "@/testing/renderWithPortQueries.tsx"

describe("PortMapping", () => {
    it("reports an unavailable exposed port to its parent", async () => {
        const onValidityChange = vi.fn()
        renderWithPortQueries(<PortMapping portFrom={80} portTo={0} onChange={vi.fn()}
            onValidityChange={onValidityChange}/>)
        expect(screen.getByText("Port 0 is outside this node's allowed pool")).toBeInTheDocument()
        await waitFor(() => expect(onValidityChange).toHaveBeenLastCalledWith(false))
    })
})
