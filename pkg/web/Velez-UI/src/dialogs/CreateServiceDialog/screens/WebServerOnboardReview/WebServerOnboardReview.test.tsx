import {render, screen} from "@testing-library/react"
import {describe, expect, it} from "vitest"

import WebServerOnboardReview, {type PreviewBlock} from "./WebServerOnboardReview.tsx"

const blocks: PreviewBlock[] = [
    {kind: "ports", title: "Port", summary: "80->80/tcp", status: "ONBOARD_PREVIEW_STATUS_MAPPED", fieldPath: "app.ports", targetSummary: "port: 80"},
    {kind: "volumes", title: "Mount", summary: "/data", status: "ONBOARD_PREVIEW_STATUS_KEPT_NOT_DECLARABLE"},
]

describe("WebServerOnboardReview", () => {
    it("renders paired blocks and kept settings", () => {
        render(<WebServerOnboardReview blocks={blocks}/>)

        expect(screen.getByText("Port")).toBeInTheDocument()
        expect(screen.getByText("app.ports")).toBeInTheDocument()
        expect(screen.getByText("80->80/tcp")).toBeInTheDocument()
        expect(screen.getByText("port: 80")).toBeInTheDocument()
        expect(screen.getByText("kept on container, not in vervonomicon")).toBeInTheDocument()
    })

    it("flags unsupported blocks", () => {
        const riskyBlocks = [...blocks, {kind: "lifecycle", title: "Compose", status: "ONBOARD_PREVIEW_STATUS_UNSUPPORTED"}]
        render(<WebServerOnboardReview blocks={riskyBlocks}/>)

        expect(screen.getByTitle("onboarding not supported")).toHaveTextContent("Compose")
    })

    it("hides ephemeral blocks", () => {
        const ephemeral = [...blocks, {kind: "runtime", title: "Ephemeral", status: "ONBOARD_PREVIEW_STATUS_EPHEMERAL"}]
        render(<WebServerOnboardReview blocks={ephemeral}/>)

        expect(screen.queryByText("Ephemeral")).not.toBeInTheDocument()
    })
})
