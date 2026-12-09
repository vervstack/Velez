import {fireEvent, render, screen} from "@testing-library/react"
import {describe, expect, it} from "vitest"

import WebServerOnboardReview, {type PreviewBlock} from "./WebServerOnboardReview.tsx"

// Mirrors the backend's shape: everything nests under top-level deployment:.
const targetYaml = [
    'version: "1"',
    "service:",
    "    name: web",
    "environment: production",
    "deployment:",
    "    app:",
    "        image: nginx:latest",
    "        command: nginx -g daemon off;",
    "        env:",
    "            PATH: /usr/bin",
    "            A: B",
    "        ports:",
    "            - port: 80",
    "              expose_to: 8080",
    "        volumes:",
    "            - name: data",
    "              path: /data",
    "",
].join("\n")

const blocks: PreviewBlock[] = [
    {
        kind: "image", title: "Image", summary: "nginx:latest", status: "ONBOARD_PREVIEW_STATUS_MAPPED",
        fieldPath: "app.image", containerJsonPath: "Config.Image",
    },
    {
        kind: "env", title: "Environment", summary: "PATH=/usr/bin", status: "ONBOARD_PREVIEW_STATUS_MAPPED",
        fieldPath: "app.env", containerJsonPath: "Config.Env",
    },
    {
        kind: "env", title: "Environment", summary: "A=B", status: "ONBOARD_PREVIEW_STATUS_MAPPED",
        fieldPath: "app.env", containerJsonPath: "Config.Env",
    },
    {
        kind: "ports", title: "Published port", summary: "8080 -> 80/tcp", status: "ONBOARD_PREVIEW_STATUS_MAPPED",
        fieldPath: "app.ports", containerJsonPath: `HostConfig.PortBindings."80/tcp"`,
    },
    {
        kind: "volumes", title: "Mount", summary: "data:/data", status: "ONBOARD_PREVIEW_STATUS_MAPPED",
        fieldPath: "app.volumes", containerJsonPath: "Mounts",
    },
    {
        kind: "labels", title: "Label", summary: "maintainer=team@example.com",
        status: "ONBOARD_PREVIEW_STATUS_MAPPED",
        fieldPath: "app.labels", containerJsonPath: `Config.Labels."maintainer"`,
    },
    {
        kind: "volumes", title: "Mount", summary: "/tmp/config:/etc/nginx",
        status: "ONBOARD_PREVIEW_STATUS_KEPT_NOT_DECLARABLE", containerJsonPath: "Mounts",
    },
]

function renderReview(blocks: PreviewBlock[]) {
    render(<WebServerOnboardReview blocks={blocks} targetYaml={targetYaml}/>)
}

function yamlAnchorLine(blockIndex: number) {
    return document.querySelector(`[data-yaml-anchor="${blockIndex}"]`)
}

describe("WebServerOnboardReview", () => {
    it("renders the curated JSON pane and the vervonomicon YAML pane", () => {
        renderReview(blocks)

        expect(screen.getByText("Container JSON")).toBeInTheDocument()
        expect(screen.getByText("Vervonomicon")).toBeInTheDocument()
        expect(screen.getByText(/"Image": "nginx:latest"/)).toBeInTheDocument()
        expect(screen.getByText('"80/tcp": "8080 -> 80/tcp"')).toBeInTheDocument()

        const yamlImageLine = screen.getByText((_, element) =>
            typeof element?.className === "string" &&
            element.className.includes("YamlLine") &&
            element.textContent?.trim() === "image: nginx:latest")
        expect(yamlImageLine).toBeInTheDocument()
    })

    it("anchors the image mapping to its YAML section line under deployment:", () => {
        renderReview(blocks)

        const anchor = yamlAnchorLine(0)
        expect(anchor).not.toBeNull()
        expect(anchor!.textContent?.trim()).toBe("image: nginx:latest")
    })

    it("anchors each env var to its own YAML entry line", () => {
        renderReview(blocks)

        const pathAnchor = yamlAnchorLine(1)
        expect(pathAnchor).not.toBeNull()
        expect(pathAnchor!.textContent?.trim()).toBe("PATH: /usr/bin")

        const aAnchor = yamlAnchorLine(2)
        expect(aAnchor).not.toBeNull()
        expect(aAnchor!.textContent?.trim()).toBe("A: B")
    })

    it("anchors a published port to its '- port:' YAML line", () => {
        renderReview(blocks)

        const anchor = yamlAnchorLine(3)
        expect(anchor).not.toBeNull()
        expect(anchor!.textContent?.trim()).toBe("- port: 80")
    })

    it("anchors a named volume to its '- name:' YAML line", () => {
        renderReview(blocks)

        const anchor = yamlAnchorLine(4)
        expect(anchor).not.toBeNull()
        expect(anchor!.textContent?.trim()).toBe("- name: data")
    })

    it("renders label values without the duplicated key", () => {
        renderReview(blocks)

        expect(screen.getByText('"maintainer": "team@example.com"')).toBeInTheDocument()
        expect(screen.queryByText(/maintainer=maintainer/)).not.toBeInTheDocument()
    })

    it("keeps env entries as full KEY=value strings in the JSON pane", () => {
        renderReview(blocks)

        expect(screen.getByText('"PATH=/usr/bin"')).toBeInTheDocument()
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
        expect(yamlAnchorLine(0)!.className).toContain("Highlighted")

        fireEvent.mouseLeave(jsonLine!)
    })
})

describe("current descriptor mappings", () => {
    it("anchors environment, networks and published ports to their entries", () => {
        const yaml = [
            "deployment:",
            "    env:",
            "        PATH:",
            "            value: /usr/bin",
            "    networks:",
            "        - type: docker",
            "          name: frontend",
            "    published:",
            "        - host: 8080",
            "          container: 80",
            "          proto: tcp",
        ].join("\n")
        const entries: PreviewBlock[] = [
            {kind: "env", summary: "PATH=/usr/bin", status: "ONBOARD_PREVIEW_STATUS_MAPPED", fieldPath: "env", containerJsonPath: "Config.Env"},
            {kind: "networks", summary: "frontend", status: "ONBOARD_PREVIEW_STATUS_MAPPED", fieldPath: "networks", containerJsonPath: "NetworkSettings.Networks.frontend"},
            {kind: "ports", summary: "8080 -> 80/tcp", status: "ONBOARD_PREVIEW_STATUS_MAPPED", fieldPath: "published", containerJsonPath: "HostConfig.PortBindings"},
        ]
        render(<WebServerOnboardReview blocks={entries} targetYaml={yaml}/>)

        expect(yamlAnchorLine(0)?.textContent?.trim()).toBe("PATH:")
        expect(yamlAnchorLine(1)?.textContent?.trim()).toBe("name: frontend")
        expect(yamlAnchorLine(2)?.textContent?.trim()).toBe("container: 80")
    })
})


describe("individual list entries", () => {
    it("anchors identical container ports by protocol and converted bind mounts by target name", () => {
        const yaml = ["deployment:", "    published:", "        - host: 8080", "          container: 80", "          proto: tcp", "        - host: 8081", "          container: 80", "          proto: udp", "    app:", "        volumes:", "            - name: app-data", "              path: /data"].join("\n")
        const entries: PreviewBlock[] = [
            {kind: "ports", summary: "8081 -> 80/udp", status: "ONBOARD_PREVIEW_STATUS_MAPPED", fieldPath: "published", containerJsonPath: "Ports.udp"},
            {kind: "ports", summary: "8080 -> 80/tcp", status: "ONBOARD_PREVIEW_STATUS_MAPPED", fieldPath: "published", containerJsonPath: "Ports.tcp"},
            {kind: "volumes", summary: "/host/data:/data", targetSummary: "app-data:/data", status: "ONBOARD_PREVIEW_STATUS_MAPPED", fieldPath: "app.volumes", containerJsonPath: "Mounts"},
        ]
        render(<WebServerOnboardReview blocks={entries} targetYaml={yaml}/>)
        const lines = document.querySelectorAll("[data-yaml-line]")
        expect(lines[6]).toHaveAttribute("data-yaml-anchor", "0")
        expect(lines[3]).toHaveAttribute("data-yaml-anchor", "1")
        expect(lines[10]).toHaveAttribute("data-yaml-anchor", "2")
    })
})


describe("missing descriptor entries", () => {
    it("does not connect a removed port to the published section header", () => {
        const entries: PreviewBlock[] = [
            {kind: "ports", summary: "8080 -> 80/tcp", status: "ONBOARD_PREVIEW_STATUS_MAPPED", fieldPath: "published", containerJsonPath: "Ports.tcp"},
        ]
        render(<WebServerOnboardReview blocks={entries} targetYaml={"deployment:\n    published: []"}/>)
        expect(yamlAnchorLine(0)).toBeNull()
    })
})
