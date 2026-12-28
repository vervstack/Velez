import {render, screen} from "@testing-library/react"
import {describe, expect, it} from "vitest"

import ObservabilityTools from "@/widgets/service/ObservabilityTools/ObservabilityTools.tsx"

describe("ObservabilityTools", () => {
    it("marks every unavailable tool with a blocked cursor tooltip and side-by-side label", () => {
        render(<ObservabilityTools/>)
        for (const label of ["Logs", "Metrics", "Traces", "Errors", "Git"]) {
            const tool = screen.getByText(label).parentElement
            expect(tool?.getAttribute("aria-disabled")).toBe("true")
            expect(tool?.getAttribute("data-tooltip-content")).toBe("not available")
            expect(tool?.getAttribute("data-tooltip-id")).toBe("root-tooltip")
        }
    })
})
