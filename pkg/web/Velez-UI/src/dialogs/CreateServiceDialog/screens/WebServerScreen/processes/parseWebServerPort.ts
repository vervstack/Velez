export function parseWebServerPort(raw: string): number | undefined {
    const value = raw.trim()
    const port = Number(value)
    return /^\d+$/.test(value) && port >= 1 && port <= 65535 ? port : undefined
}
