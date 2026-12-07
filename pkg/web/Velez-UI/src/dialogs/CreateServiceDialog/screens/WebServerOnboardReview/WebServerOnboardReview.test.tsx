import {fireEvent, render, screen} from "@testing-library/react"
import {describe, expect, it} from "vitest"

import WebServerOnboardReview, {type PreviewBlock} from "./WebServerOnboardReview.tsx"

const targetYaml = [
    'version: "1"',
    "service:",
    "    name: web",
    "deployment:",
    "    app:",
    "        image: nginx:latest",
    "        ports:",
    "            - port: 80",
    "              expose_to: 8080",
    "",
].join("\n")

const blocks: PreviewBlock[] = [
    {
        kind: "image", title: "Image", summary: "nginx:latest", status: "ONBOARD_PREVIEW_STATUS_MAPPED",
        fieldPath: "app.image", containerJsonPath: "Config.Image",
    },
    {
        kind: "ports", title: "Published port", summary: "8080 -> 80/tcp", status: "ONBOARD_PREVIEW_STATUS_MAPPED",
        fieldPath: "app.ports", containerJsonPath: `HostConfig.PortBindings."80/tcp"`,
    },
    {
        kind: "volumes", title: "Mount", summary: "/data:/data", status: "ONBOARD_PREVIEW_STATUS_KEPT_NOT_DECLARABLE",
        containerJsonPath: "Mounts",
    },
]

function renderReview(blocks: PreviewBlock[]) {
    render(<WebServerOnboardReview blocks={blocks} targetYaml={targetYaml}/>)
}

describe("WebServerOnboardReview", () => {
    it("renders the curated JSON pane and the vervonomicon YAML pane", () => {
        renderReview(blocks)

        expect(screen.getByText("Container JSON")).toBeInTheDocument()
        expect(screen.getByText("Vervonomicon")).toBeInTheDocument()
        expect(screen.getByText(/"Image": "nginx:latest"/)).toBeInTheDocument()
        expect(screen.getByText('"80/tcp": "8080 -> 80/tcp"')).toBeInTheDocument()
        expect(screen.getByText('"Mounts": "/data:/data"')).toBeInTheDocument()

        const yamlImageLine = screen.getByText((_, element) =>
            typeof element?.className === "string" &&
            element.className.includes("YamlLine") &&
            element.textContent?.trim() === "image: nginx:latest")
        expect(yamlImageLine).toBeInTheDocument()

        const yamlServiceLine = screen.getByText((_, element) =>
            typeof element?.className === "string" &&
            element.className.includes("YamlLine") &&
            element.textContent?.trim() === "name: web")
        expect(yamlServiceLine).toBeInTheDocument()
    })

    it("keeps the kept-on-container hint on kept lines", () => {
        renderReview(blocks)

        expect(screen.getByText("kept on container, not in vervonomicon")).toBeInTheDocument()
    })

    it("flags unsupported curated lines with the tooltip", () => {
        renderReview([
            ...blocks,
            {
                kind: "networks", title: "Network", summary: "frontend", status: "ONBOARD_PREVIEW_STATUS_UNSUPPORTED",
                containerJsonPath: `NetworkSettings.Networks."frontend"`,
            },
        ])

        expect(screen.getByTitle("onboarding not supported")).toHaveTextContent('"frontend": "frontend"')
    })

    it("collects blocks without a JSON path into the everything-else collapsible", () => {
        renderReview([
            ...blocks,
            {kind: "sidecars", title: "Network sidecar", summary: "web-sidecar", status: "ONBOARD_PREVIEW_STATUS_UNSUPPORTED"},
        ])

        expect(screen.getByText("Everything else")).toBeInTheDocument()
        expect(screen.getByText("Network sidecar")).toBeInTheDocument()
        expect(screen.getByText("web-sidecar")).toBeInTheDocument()
    })

    it("filters out ephemeral blocks", () => {
        renderReview([
            ...blocks,
            {kind: "runtime", title: "Ephemeral", summary: "hidden", status: "ONBOARD_PREVIEW_STATUS_EPHEMERAL"},
        ])

        expect(screen.queryByText("hidden")).not.toBeInTheDocument()
    })

    it("highlights both ends of a mapping on hover", () => {
        renderReview(blocks)

        const jsonLine = screen.getByText(/"Image": "nginx:latest"/).closest("[data-json-block]")
        expect(jsonLine).not.toBeNull()

        fireEvent.mouseEnter(jsonLine!)

        expect(jsonLine!.className).toContain("Highlighted")

        fireEvent.mouseLeave(jsonLine!)
    })
})
