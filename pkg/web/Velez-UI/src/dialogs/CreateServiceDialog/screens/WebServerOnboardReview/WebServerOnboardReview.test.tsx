import {fireEvent, render, screen} from "@testing-library/react"
import {describe, expect, it, vi} from "vitest"

import WebServerOnboardReview, {type PreviewBlock} from "./WebServerOnboardReview.tsx"

const blocks: PreviewBlock[] = [
    {kind: "ports", title: "Port", summary: "80->80/tcp", status: "ONBOARD_PREVIEW_STATUS_MAPPED", fieldPath: "app.ports", targetSummary: "port: 80"},
    {kind: "volumes", title: "Mount", summary: "/data", status: "ONBOARD_PREVIEW_STATUS_KEPT_NOT_DECLARABLE"},
]

describe("WebServerOnboardReview", () => {
    it("renders paired blocks and kept settings", () => {
        const onboard = vi.fn()
        render(<WebServerOnboardReview blocks={blocks} isSubmitting={false} onBack={vi.fn()} onOnboard={onboard}/>)

        expect(screen.getByText("Port")).toBeInTheDocument()
        expect(screen.getByText("app.ports")).toBeInTheDocument()
        expect(screen.getByText("80->80/tcp")).toBeInTheDocument()
        expect(screen.getByText("port: 80")).toBeInTheDocument()
        expect(screen.getByText("kept on container, not in vervonomicon")).toBeInTheDocument()
        fireEvent.click(screen.getByRole("button", {name: "Onboard"}))
        expect(onboard).toHaveBeenCalledOnce()
    })

    it("requires risk acceptance before onboarding", () => {
        const onboard = vi.fn()
        const riskyBlocks = [...blocks, {kind: "lifecycle", title: "Compose", status: "ONBOARD_PREVIEW_STATUS_UNSUPPORTED"}]
        render(<WebServerOnboardReview blocks={riskyBlocks} isSubmitting={false} onBack={vi.fn()} onOnboard={onboard}/>)

        expect(screen.getByTitle("onboarding not supported")).toHaveTextContent("Compose")
        fireEvent.click(screen.getByRole("button", {name: "Onboard with risks"}))
        expect(onboard).not.toHaveBeenCalled()
        fireEvent.click(screen.getByRole("button", {name: "Accept risks and onboard"}))
        expect(onboard).toHaveBeenCalledOnce()
    })
})
