const INSTANCE_NAME_PATTERN = /^[a-z0-9][a-z0-9_-]{1,31}(?![\s\S])/
const INSTANCE_NAME_ERROR =
    "Instance name must be 2-32 characters: lowercase letters, digits, - and _, starting with a letter or digit"

export function validateInstanceName(name: string): string | undefined {
    const trimmed = name.trim()
    if (trimmed === "") {
        return undefined
    }
    return INSTANCE_NAME_PATTERN.test(trimmed) ? undefined : INSTANCE_NAME_ERROR
}

export function validateDnsInstanceName(name: string): string | undefined {
    const trimmed = name.trim()
    if (!trimmed) return undefined
    if (!/^[a-z0-9][a-z0-9-]{0,30}[a-z0-9](?![\s\S])/.test(trimmed)) {
        return "Instance name must be 2-32 characters: lowercase letters, digits and hyphens, " +
            "starting and ending with a letter or digit"
    }
    return undefined
}

export function validateWebServerName(name: string): string | undefined {
    const trimmed = name.trim()
    if (!trimmed) return undefined
    if (!/^[a-zA-Z0-9][a-zA-Z0-9_-]{1,31}(?![\s\S])/.test(trimmed)) {
        return "Name must be 2-32 characters: letters, digits, - and _, starting with a letter or digit"
    }
    return undefined
}

export function validateServiceName(name: string): string | undefined {
    if (!name) return undefined
    if (!/^[a-zA-Z0-9_]{4,}(?![\s\S])/.test(name)) {
        return "Service name must be at least 4 characters and contain only letters, digits and underscores"
    }
    return undefined
}

export function validateDockerName(name: string): string | undefined {
    if (!name) return undefined
    if (!/^[a-zA-Z0-9][a-zA-Z0-9_.-]+(?![\s\S])/.test(name)) {
        return "Name must contain at least 2 characters: letters, digits, _, . or -, starting with a letter or digit"
    }
    return undefined
}

export function validateCronName(name: string): string | undefined {
    if (!name) return undefined
    if (!/^[a-zA-Z0-9][a-zA-Z0-9_.-]*(?![\s\S])/.test(name)) {
        return "Name must contain letters, digits, _, . or -, starting with a letter or digit"
    }
    return undefined
}
