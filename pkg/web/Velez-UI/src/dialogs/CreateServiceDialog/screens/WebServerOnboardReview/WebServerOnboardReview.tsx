import {useLayoutEffect, useMemo, useRef, useState, type CSSProperties, type ReactNode} from "react"

import cls from "./WebServerOnboardReview.module.css"

const NOT_EXPORTED_TOOLTIP = "You disabled port export — this port will not be published on the host"

export interface PreviewBlock {
    kind?: string
    title?: string
    summary?: string
    status?: string
    fieldPath?: string
    targetSummary?: string
    containerJsonPath?: string
    hint?: string
}

interface Props {
    blocks: PreviewBlock[]
    targetYaml: string
}

const mapped = "ONBOARD_PREVIEW_STATUS_MAPPED"
const kept = "ONBOARD_PREVIEW_STATUS_KEPT_NOT_DECLARABLE"
const unsupported = "ONBOARD_PREVIEW_STATUS_UNSUPPORTED"
const notExported = "ONBOARD_PREVIEW_STATUS_NOT_EXPORTED"

const kindColors: Record<string, string> = {
    image: "#7db8dc", command: "#b48fd1", ports: "#7fc97f", env: "#a68fd1",
    volumes: "#d1ab6e", networks: "#7db8dc", restart: "#d1ab6e", labels: "#8fb8a3",
    healthcheck: "#d18fa8", probes: "#d1a97e", sidecars: "#8f96d1", resources: "#a8bd7e",
    entrypoint: "#b0b8c1", lifecycle: "#d18f8f",
}

// parseJsonPath splits a docker-inspect JSON path on dots, honouring quoted
// segments: HostConfig.PortBindings."80/tcp" -> [HostConfig, PortBindings, 80/tcp].
function parseJsonPath(path: string): string[] {
    const segments: string[] = []
    let current = ""
    let inQuotes = false

    for (const char of path) {
        if (char === '"') {
            inQuotes = !inQuotes
            continue
        }
        if (char === "." && !inQuotes) {
            segments.push(current)
            current = ""
            continue
        }
        current += char
    }

    if (current !== "") {
        segments.push(current)
    }

    return segments
}

interface JsonNode {
    segment: string
    children: JsonNode[]
    childMap: Map<string, JsonNode>
    blockIndexes: number[]
}

function newNode(segment: string): JsonNode {
    return {segment, children: [], childMap: new Map(), blockIndexes: []}
}

function insertBlock(root: JsonNode, segments: string[], blockIndex: number) {
    let node = root

    for (const segment of segments) {
        let child = node.childMap.get(segment)
        if (!child) {
            child = newNode(segment)
            node.childMap.set(segment, child)
            node.children.push(child)
        }
        node = child
    }

    node.blockIndexes.push(blockIndex)
}

interface JsonLine {
    text: string
    blockIndex: number | null
}

function renderJsonTree(
    node: JsonNode, depth: number, lines: JsonLine[], source: PreviewBlock[],
) {
    const pad = "    ".repeat(depth)

    if (node.children.length === 0) {
        // Label summaries are "key=value"; the key already renders as the
        // JSON object key from the container_json_path segment.
        const value = (index: number) => {
            const summary = source[index].summary ?? ""
            const rendered = source[index].kind === "labels" ? summary.slice(summary.indexOf("=") + 1) : summary

            return JSON.stringify(rendered)
        }

        if (node.blockIndexes.length === 1) {
            lines.push({
                text: `${pad}"${node.segment}": ${value(node.blockIndexes[0])}`,
                blockIndex: node.blockIndexes[0],
            })

            return
        }

        lines.push({text: `${pad}"${node.segment}": [`, blockIndex: null})
        for (const index of node.blockIndexes) {
            lines.push({text: `${"    ".repeat(depth + 1)}${value(index)}`, blockIndex: index})
        }
        lines.push({text: `${pad}]`, blockIndex: null})

        return
    }

    lines.push({text: `${pad}"${node.segment}": {`, blockIndex: null})
    for (const child of node.children) {
        renderJsonTree(child, depth + 1, lines, source)
    }
    lines.push({text: `${pad}}`, blockIndex: null})
}

// computeYamlPaths derives the dotted key path of every YAML line from its
// indentation; "- key:" list items count as a key at the dash's indent.
function computeYamlPaths(lines: string[]): string[][] {
    const paths: string[][] = []
    const stack: { indent: number, key: string }[] = []

    for (const line of lines) {
        if (line.trim() === "" || line.trimStart().startsWith("#")) {
            paths.push([])
            continue
        }

        const indent = line.length - line.trimStart().length
        const isListItem = line.trimStart().startsWith("- ")
        const keyIndent = indent + (isListItem ? 2 : 0)
        const content = line.trimStart().replace(/^- /, "")

        while (stack.length > 0 && stack[stack.length - 1].indent >= keyIndent) {
            stack.pop()
        }

        const match = content.match(/^([^:]+?):/)
        if (match) {
            stack.push({indent: keyIndent, key: match[1].trim().replace(/"/g, "")})
        }

        paths.push(stack.map((item) => item.key))
    }

    return paths
}

// highlightYaml tokenizes one YAML line with a minimal hand-rolled
// highlighter - no dependencies, colors from theme tokens.
function highlightYaml(line: string): ReactNode {
    if (line.trim() === "") return " "

    const indentLength = line.length - line.trimStart().length
    const indent = line.slice(0, indentLength)
    let rest = line.slice(indentLength)

    const parts: ReactNode[] = [<span key="indent">{indent}</span>]

    if (rest.trimStart().startsWith("#")) {
        return <span className={cls.TokComment}>{line}</span>
    }

    if (rest.startsWith("- ")) {
        parts.push(<span key="dash" className={cls.TokPunct}>- </span>)
        rest = rest.slice(2)
    }

    const keyMatch = rest.match(/^([^:]+?):(.*)$/)
    if (!keyMatch) {
        parts.push(<span key="value" className={cls.TokStr}>{rest}</span>)
        return parts
    }

    parts.push(<span key="key" className={cls.TokKey}>{keyMatch[1]}</span>)
    parts.push(<span key="colon" className={cls.TokPunct}>:</span>)

    const value = keyMatch[2]
    if (value.trim() === "") {
        parts.push(value)
    } else {
        const leading = value.match(/^\s*/)![0]
        const scalar = value.trim()
        parts.push(leading)
        parts.push(
            <span key="value" className={/^-?\d+(\.\d+)?$/.test(scalar) ? cls.TokNum : cls.TokStr}>{scalar}</span>,
        )
    }

    return parts
}

interface Curve {
    blockIndex: number
    x1: number
    y1: number
    x2: number
    y2: number
    color: string
}

export default function WebServerOnboardReview({blocks, targetYaml}: Props) {
    const panesRef = useRef<HTMLDivElement>(null)
    const jsonPaneRef = useRef<HTMLDivElement>(null)
    const yamlPaneRef = useRef<HTMLDivElement>(null)
    const overlayRef = useRef<SVGSVGElement>(null)
    const [curves, setCurves] = useState<Curve[]>([])
    const [hovered, setHovered] = useState<number | null>(null)

    const visibleBlocks = useMemo(
        () => blocks.filter((block) => block.status !== "ONBOARD_PREVIEW_STATUS_EPHEMERAL"),
        [blocks],
    )

    const jsonLines = useMemo(() => {
        const root = newNode("")
        visibleBlocks.forEach((block, index) => {
            if (block.containerJsonPath) {
                insertBlock(root, parseJsonPath(block.containerJsonPath), index)
            }
        })

        const lines: JsonLine[] = [{text: "{", blockIndex: null}]
        for (const child of root.children) {
            renderJsonTree(child, 1, lines, visibleBlocks)
        }
        lines.push({text: "}", blockIndex: null})

        return lines
    }, [visibleBlocks])

    const yamlLines = useMemo(() => targetYaml.split("\n"), [targetYaml])
    const yamlPaths = useMemo(() => computeYamlPaths(yamlLines), [yamlLines])

    const unmappedBlocks = useMemo(
        () => visibleBlocks.filter((block) => !block.containerJsonPath),
        [visibleBlocks],
    )

    // anchorLines: visible block index -> YAML line index, for mapped blocks.
    // A fieldPath like "app.env" anchors to the entry line under it
    // ("deployment.app.env.PATH"); for repeated entries (env vars, published
    // ports, volumes) the block's own value picks the exact line.
    const anchorLines = useMemo(() => {
        const anchors = new Map<number, number>()
        const usedLines = new Set<number>()

        // suffixAfter returns the dotted path remainder past the fieldPath,
        // or null when the joined path does not contain the fieldPath as a
        // whole segment sequence: "deployment.app.env.PATH" -> "PATH".
        function suffixAfter(joined: string, fieldPath: string): string | null {
            if (joined === fieldPath) return ""
            if (joined.startsWith(fieldPath + ".")) return joined.slice(fieldPath.length + 1)
            if (joined.endsWith("." + fieldPath)) return ""

            const marker = "." + fieldPath + "."
            const at = joined.indexOf(marker)
            if (at >= 0) return joined.slice(at + marker.length)

            return null
        }

        visibleBlocks.forEach((block, index) => {
            if (block.status !== mapped || !block.fieldPath) return

            const fieldPath = block.fieldPath
            const candidates: { lineIndex: number, suffix: string }[] = []

            yamlPaths.forEach((path, lineIndex) => {
                if (path.length === 0) return

                const suffix = suffixAfter(path.join("."), fieldPath)
                if (suffix !== null) {
                    candidates.push({lineIndex, suffix})
                }
            })

            if (candidates.length === 0) return

            const preferred = candidates.find(({lineIndex, suffix}) => {
                if (usedLines.has(lineIndex)) return false
                const line = yamlLines[lineIndex]
                const valueMatch = line.match(/:\s*"?([^"\s][^"]*?)"?\s*$/)
                const value = valueMatch ? valueMatch[1].trim() : ""

                if (block.kind === "env") {
                    const key = (block.summary ?? "").split("=")[0]
                    return suffix === key
                }
                if (block.kind === "ports") {
                    // summary: "8080 -> 80/tcp"; the YAML line is "- port: 80".
                    const containerPort = (block.summary ?? "").split("->")[1]?.trim().split("/")[0]
                    if ((suffix !== "port" && suffix !== "container") || value !== containerPort) return false
                    const protocol = (block.summary ?? "").split("/")[1]?.trim()
                    if (suffix === "port" || !protocol) return true
                    for (let nextIndex = lineIndex + 1; nextIndex < yamlLines.length; nextIndex++) {
                        const next = yamlLines[nextIndex].trim()
                        if (next.startsWith("- ")) break
                        if (next.startsWith("proto:")) return next.slice("proto:".length).trim() === protocol
                    }
                    return false
                }
                if (block.kind === "volumes") {
                    // summary: "<name>:<path>"; the YAML line is "- name: <name>".
                    const name = (block.targetSummary ?? block.summary ?? "").split(":")[0]
                    return suffix === "name" && value === name
                }
                if (block.kind === "networks") {
                    return suffix === "name" && value === (block.summary ?? "")
                }
                if (block.kind === "labels") {
                    const key = (block.summary ?? "").split("=")[0]
                    return suffix === key
                }

                return suffix === ""
            })

            const isRepeated = ["env", "ports", "volumes", "networks", "labels"].includes(block.kind ?? "")
            const lineIndex = preferred?.lineIndex ?? (isRepeated
                ? undefined : candidates.find((candidate) => !usedLines.has(candidate.lineIndex))?.lineIndex)
            if (lineIndex == null) return

            anchors.set(index, lineIndex)
            usedLines.add(lineIndex)
        })

        return anchors
    }, [visibleBlocks, yamlPaths, yamlLines])

    useLayoutEffect(() => {
        const container = panesRef.current
        const jsonPane = jsonPaneRef.current
        const yamlPane = yamlPaneRef.current
        const overlay = overlayRef.current
        if (!container || !jsonPane || !yamlPane || !overlay) return

        function recompute() {
            const containerRect = container!.getBoundingClientRect()

            // The overlay lives in content coordinates: it spans the whole
            // scrollable extent, not just the visible viewport.
            overlay!.style.width = `${container!.scrollWidth}px`
            overlay!.style.height = `${container!.scrollHeight}px`

            const blockLineElements = new Map<number, HTMLElement>()
            jsonPane!.querySelectorAll<HTMLElement>("[data-json-block]").forEach((element) => {
                blockLineElements.set(Number(element.dataset.jsonBlock), element)
            })

            const yamlLineElements = Array.from(
                yamlPane!.querySelectorAll<HTMLElement>("[data-yaml-line]"),
            )

            const x1 = jsonPane!.getBoundingClientRect().right - containerRect.left + container!.scrollLeft
            const x2 = yamlPane!.getBoundingClientRect().left - containerRect.left + container!.scrollLeft

            const next: Curve[] = []

            anchorLines.forEach((yamlIndex, blockIndex) => {
                const leftEl = blockLineElements.get(blockIndex)
                const rightEl = yamlLineElements[yamlIndex]
                if (!leftEl || !rightEl) return

                const y1 = leftEl.getBoundingClientRect().top - containerRect.top +
                    container!.scrollTop + leftEl.offsetHeight / 2
                const y2 = rightEl.getBoundingClientRect().top - containerRect.top +
                    container!.scrollTop + rightEl.offsetHeight / 2
                const color = kindColors[visibleBlocks[blockIndex].kind?.toLowerCase() ?? ""] ?? "#8f96b8"

                next.push({blockIndex, x1, y1, x2, y2, color})
            })

            setCurves(next)
        }

        recompute()

        // Panes scroll independently - curves must follow the lines.
        jsonPane.addEventListener("scroll", recompute)
        yamlPane.addEventListener("scroll", recompute)
        window.addEventListener("resize", recompute)

        return () => {
            jsonPane.removeEventListener("scroll", recompute)
            yamlPane.removeEventListener("scroll", recompute)
            window.removeEventListener("resize", recompute)
        }
    }, [anchorLines, visibleBlocks, jsonLines, yamlLines])

    function renderJsonLine(line: JsonLine, index: number) {
        if (line.blockIndex == null) {
            return <div key={index} className={cls.JsonLine}>{line.text}</div>
        }

        const block = visibleBlocks[line.blockIndex]
        const color = kindColors[block.kind?.toLowerCase() ?? ""] ?? "#8f96b8"
        const isUnsupported = block.status === unsupported
        const isNotExported = block.status === notExported
        const isKept = block.status === kept
        const isMapped = block.status === mapped
        const chipStyle = {"--chip-color": color} as CSSProperties

        return (
            <div
                key={index}
                className={`${cls.JsonLine} ${cls.GutterLine} ${
                    isUnsupported ? cls.UnsupportedLine : isKept || isNotExported ? cls.KeptLine : ""} ${
                    hovered === line.blockIndex ? cls.Highlighted : ""}`}
                data-json-block={line.blockIndex}
                title={isUnsupported ? "onboarding not supported" : isKept && block.hint ? block.hint : undefined}
                onMouseEnter={() => setHovered(line.blockIndex)}
                onMouseLeave={() => setHovered(null)}
            >
                {isNotExported && (
                    <span className={cls.PortWarning} title={NOT_EXPORTED_TOOLTIP}>▲</span>
                )}
                {isMapped && <span className={cls.Chip} style={chipStyle}/>}
                <span className={cls.LineText}>{line.text}</span>
                {isKept && <small className={cls.KeptHint}>{block.hint || "kept on container, not in vervonomicon"}</small>}
            </div>
        )
    }

    const anchorByYamlLine = useMemo(() => {
        const byLine = new Map<number, number>()
        anchorLines.forEach((yamlIndex, blockIndex) => {
            if (!byLine.has(yamlIndex)) {
                byLine.set(yamlIndex, blockIndex)
            }
        })
        return byLine
    }, [anchorLines])

    return (
        <div className={cls.Review}>
            <div className={cls.Panes} ref={panesRef}>
                <div className={cls.JsonPane} ref={jsonPaneRef}>
                    <h3 className={cls.PaneTitle}>Container JSON</h3>
                    <div className={cls.Code}>
                        {jsonLines.map(renderJsonLine)}
                    </div>
                    {unmappedBlocks.length > 0 && (
                        <details className={cls.EverythingElse} open={unmappedBlocks.some((block) => block.status === unsupported)}>
                            <summary className={cls.EverythingElseSummary}>Everything else</summary>
                            <div className={cls.EverythingElseBody}>
                                <div className={cls.EverythingElseInner}>
                                    {unmappedBlocks.map((block, index) => (
                                        <div key={index} className={`${cls.PlainLine} ${block.status === unsupported ? cls.UnsupportedLine : ""}`}
                                            title={block.status === unsupported ? "onboarding not supported" : undefined}>
                                            <strong>{block.title}</strong>
                                            <span>{block.summary}</span>
                                        </div>
                                    ))}
                                </div>
                            </div>
                        </details>
                    )}
                </div>
                <svg className={cls.Overlay} ref={overlayRef} aria-hidden="true">
                    {curves.map((curve) => {
                        const midX = (curve.x1 + curve.x2) / 2

                        return (
                            <path
                                key={curve.blockIndex}
                                d={`M ${curve.x1} ${curve.y1} C ${midX} ${curve.y1}, ${midX} ${curve.y2}, ${curve.x2} ${curve.y2}`}
                                stroke={curve.color}
                                className={`${cls.Curve} ${hovered === curve.blockIndex ? cls.CurveHovered : ""}`}
                            />
                        )
                    })}
                </svg>
                <div className={cls.YamlPane} ref={yamlPaneRef}>
                    <h3 className={cls.PaneTitle}>Vervonomicon</h3>
                    <div className={cls.Code}>
                        {targetYaml.trim() !== ""
                            ? yamlLines.map((line, index) => {
                                const anchorBlock = anchorByYamlLine.get(index)

                                return (
                                    <div
                                        key={index}
                                        className={`${cls.YamlLine} ${
                                            anchorBlock != null && hovered === anchorBlock ? cls.Highlighted : ""}`}
                                        data-yaml-line
                                        data-yaml-anchor={anchorBlock ?? undefined}
                                        onMouseEnter={anchorBlock != null ? () => setHovered(anchorBlock) : undefined}
                                        onMouseLeave={anchorBlock != null ? () => setHovered(null) : undefined}
                                    >
                                        {highlightYaml(line)}
                                    </div>
                                )
                            })
                            : <div className={cls.PlainLine}>No vervonomicon target rendered.</div>}
                    </div>
                </div>
            </div>
        </div>
    )
}
