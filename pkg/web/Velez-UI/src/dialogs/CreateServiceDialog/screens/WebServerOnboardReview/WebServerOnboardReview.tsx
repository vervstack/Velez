import type {CSSProperties} from "react"

import cls from "./WebServerOnboardReview.module.css"

export interface PreviewBlock {
    kind?: string
    title?: string
    summary?: string
    status?: string
    fieldPath?: string
    targetSummary?: string
}

interface Props {
    blocks: PreviewBlock[]
}

const mapped = "ONBOARD_PREVIEW_STATUS_MAPPED"
const kept = "ONBOARD_PREVIEW_STATUS_KEPT_NOT_DECLARABLE"
const unsupported = "ONBOARD_PREVIEW_STATUS_UNSUPPORTED"

const colors: Record<string, string> = {
    image: "blue", command: "violet", ports: "green", env: "violet",
    volumes: "blue", networks: "blue", restart: "violet", labels: "green",
    healthcheck: "red", probes: "green", sidecars: "violet", resources: "green",
}

export default function WebServerOnboardReview({blocks}: Props) {
    const visibleBlocks = blocks.filter((block) => block.status !== "ONBOARD_PREVIEW_STATUS_EPHEMERAL")

    return <div className={cls.Review}>
        <h3>Review onboarding</h3>
        <div className={cls.Headings}><strong>Current container</strong><strong>Vervonomicon</strong></div>
        <div className={cls.Blocks}>
            {visibleBlocks.map((block, index) => {
                const isMapped = block.status === mapped
                const isUnsupported = block.status === unsupported
                const color = colors[block.kind?.toLowerCase() ?? ""] ?? "blue"
                const style = {"--block-color": `var(--${color})`, "--block-background": `var(--${color}-dim)`} as CSSProperties
                return <div className={cls.Row} key={`${block.kind}-${index}`} style={style}>
                    <div className={`${cls.Block} ${isMapped ? cls.Mapped : cls.Neutral} ${isUnsupported ? cls.Unsupported : ""}`}
                        title={isUnsupported ? "onboarding not supported" : undefined}>
                        <strong>{block.title}</strong><span>{block.summary}</span>
                        {block.status === kept && <small>kept on container, not in vervonomicon</small>}
                    </div>
                    {isMapped && <>
                        <svg className={cls.Connector} viewBox="0 0 100 40" preserveAspectRatio="none" aria-hidden="true">
                            <path d="M 0 20 C 40 4, 60 36, 100 20"/>
                        </svg>
                        <div className={`${cls.Block} ${cls.Mapped} ${cls.Target}`}>
                            <strong>{block.fieldPath}</strong><span>{block.targetSummary ?? block.summary}</span>
                        </div>
                    </>}
                </div>
            })}
        </div>
    </div>
}
