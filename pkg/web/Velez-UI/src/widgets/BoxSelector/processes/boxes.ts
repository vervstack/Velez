export const DEFAULT_BOX = "small"
export const BOX_OPTIONS = [DEFAULT_BOX, "medium", "large"] as const

export type Box = typeof BOX_OPTIONS[number]

export function resolveBox(value?: string): Box {
    return BOX_OPTIONS.find((option) => option === value) ?? DEFAULT_BOX
}
