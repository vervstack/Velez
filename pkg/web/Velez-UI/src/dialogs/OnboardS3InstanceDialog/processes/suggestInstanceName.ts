export function suggestInstanceName(containerName: string): string {
    const name = containerName.toLowerCase()
        .replace(/[^a-z0-9_-]+/g, "-")
        .replace(/^[-_]+/, "")
        .slice(0, 32)

    if (!name) return "garage"
    if (name.length === 1) return name + "-s3"
    return name
}
