export type PortRow = {kind: "single"; port: string} | {kind: "range"; from: string; to: string}
export type PortRange = {fromPort: number; toPort: number}

export function initialPortRows(ranges?: {fromPort?: number; toPort?: number}[]): PortRow[] {
    return (ranges ?? []).map(({fromPort, toPort}) => fromPort === toPort
        ? {kind: "single", port: String(fromPort ?? "")}
        : {kind: "range", from: String(fromPort ?? ""), to: String(toPort ?? "")})
}

function validPort(value: string): boolean {
    return /^\d+$/.test(value) && Number(value) >= 1 && Number(value) <= 65535
}

export function rowsToRanges(rows: PortRow[]): {ranges: PortRange[]; error: string} {
    const ranges: PortRange[] = []
    for (const row of rows) {
        const from = row.kind === "single" ? row.port : row.from
        const to = row.kind === "single" ? row.port : row.to
        if (!validPort(from) || !validPort(to)) return {ranges: [], error: "Enter ports between 1 and 65535."}
        if (Number(from) > Number(to)) return {ranges: [], error: "Range start must not exceed its end."}
        ranges.push({fromPort: Number(from), toPort: Number(to)})
    }
    ranges.sort((a, b) => a.fromPort - b.fromPort)
    let count = 0
    for (let i = 0; i < ranges.length; i++) {
        if (i > 0 && ranges[i].fromPort <= ranges[i - 1].toPort) {
            return {ranges: [], error: "Port ranges must not overlap."}
        }
        count += ranges[i].toPort - ranges[i].fromPort + 1
    }
    if (count > 500) return {ranges: [], error: "At most 500 ports can be exposed."}
    return {ranges, error: ""}
}

export function socketPortError(portText: string, ranges: PortRange[]): string {
    if (!portText.trim()) return ""
    if (!validPort(portText)) return "Enter a socket port between 1 and 65535."
    const port = Number(portText)
    return ranges.some((range) => port >= range.fromPort && port <= range.toPort)
        ? "Socket port must not overlap exposed ports." : ""
}

export function makeRange(row: Extract<PortRow, {kind: "single"}>): PortRow {
    return {kind: "range", from: row.port.trim(), to: row.port.trim()}
}
