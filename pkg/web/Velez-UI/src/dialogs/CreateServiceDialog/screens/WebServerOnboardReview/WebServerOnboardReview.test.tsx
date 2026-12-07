import {readFileSync} from "node:fs"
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
        expect(screen.getByText("Port").parentElement?.parentElement).toHaveStyle({"--block-color": "var(--green)"})
        expect(screen.getByText("app.ports")).toBeInTheDocument()
        expect(screen.getByText("80->80/tcp")).toBeInTheDocument()
        expect(screen.getByText("port: 80")).toBeInTheDocument()
        expect(screen.getByText("kept on container, not in vervonomicon")).toBeInTheDocument()
    })

    it("flags unsupported blocks", () => {
        const riskyBlocks = [...blocks, {kind: "lifecycle", title: "Compose", status: "ONBOARD_PREVIEW_STATUS_UNSUPPORTED"}]
        render(<WebServerOnboardReview blocks={riskyBlocks}/>)

        expect(screen.getByTitle("onboarding not supported")).toHaveTextContent("Compose")
        expect(screen.getByTitle("onboarding not supported").className).toContain("Unsupported")
    })

    it("hides ephemeral blocks", () => {
        const ephemeral = [...blocks, {kind: "runtime", title: "Ephemeral", status: "ONBOARD_PREVIEW_STATUS_EPHEMERAL"}]
        render(<WebServerOnboardReview blocks={ephemeral}/>)

        expect(screen.queryByText("Ephemeral")).not.toBeInTheDocument()
    })
    it("maps block kinds to theme accents and highlights unsupported blocks in red", () => {
        const kinds = ["image", "ports", "command", "healthcheck"]
        render(<WebServerOnboardReview blocks={kinds.map((kind) => ({
            kind, title: kind, status: "ONBOARD_PREVIEW_STATUS_MAPPED",
        })).concat([{kind: "ports", title: "Unsupported", status: "ONBOARD_PREVIEW_STATUS_UNSUPPORTED"}])}/>)

        for (const [kind, accent] of [["image", "blue"], ["ports", "green"], ["command", "violet"], ["healthcheck", "red"]]) {
            const row = screen.getByText(kind).parentElement?.parentElement
            expect(row).toHaveStyle({"--block-color": `var(--${accent})`, "--block-background": `var(--${accent}-dim)`})
        }
        expect(screen.getByTitle("onboarding not supported")).toHaveTextContent("Unsupported")
        const styles = readFileSync("src/dialogs/CreateServiceDialog/screens/WebServerOnboardReview/WebServerOnboardReview.module.css", "utf8")
        expect(styles).toMatch(/\.Unsupported\s*\{[^}]*border-color:\s*var\(--red\)/)
        expect(styles).toMatch(/\.Unsupported\s*\{[^}]*background:\s*var\(--red-dim\)/)
    })

})
