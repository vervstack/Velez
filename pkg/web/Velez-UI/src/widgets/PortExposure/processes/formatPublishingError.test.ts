import {describe, expect, it} from "vitest"

import {formatPublishingError} from "@/widgets/PortExposure/processes/formatPublishingError.ts"

describe("formatPublishingError", () => {
    it.each([
        "Port 53741 is already in use",
        "Port 53742 is outside the configured port pool",
        "No ports are available for automatic selection",
        "Enter a whole port from 1 to 65535",
        "Port must be empty when exposure is disabled",
        "This runtime requires a published Registry port",
    ])("extracts %s from a wrapped error", (message) => {
        expect(formatPublishingError(`task failed: ${message}: deployment details`)).toBe(message)
    })

    it("preserves other errors", () => {
        const message = "error applying garage layout"
        expect(formatPublishingError(message)).toBe(message)
    })
})
