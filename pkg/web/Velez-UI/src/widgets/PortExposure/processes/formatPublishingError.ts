const portError = /Port \d+ is (?:already in use|outside the configured port pool)/
const publishingErrors = [
    "No ports are available for automatic selection",
    "Enter a whole port from 1 to 65535",
    "Port must be empty when exposure is disabled",
    "This runtime requires a published Registry port",
]

export function formatPublishingError(message: string): string {
    return message.match(portError)?.[0] ?? publishingErrors.find((error) => message.includes(error)) ?? message
}
