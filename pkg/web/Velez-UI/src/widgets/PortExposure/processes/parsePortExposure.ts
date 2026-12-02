export function parsePortExposure(value: string): number | undefined | null {
    const trimmed = value.trim()
    if (!trimmed) return undefined

    const port = Number(trimmed)
    if (!/^[0-9]+$/.test(trimmed) || port < 1 || port > 65535) return null

    return port
}
