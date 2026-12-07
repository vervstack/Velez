import {useState, type CSSProperties} from "react"

import Button from "@/components/base/Button.tsx"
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
    isSubmitting: boolean
    onBack: () => void
    onOnboard: () => void
}

const mapped = "ONBOARD_PREVIEW_STATUS_MAPPED"
const kept = "ONBOARD_PREVIEW_STATUS_KEPT_NOT_DECLARABLE"
const unsupported = "ONBOARD_PREVIEW_STATUS_UNSUPPORTED"

const colors: Record<string, string> = {
    image: "#dcebf5", command: "#eee2f5", ports: "#dff1df", env: "#e9e1f6",
    volumes: "#f4e9d8", networks: "#daeaf7", restart: "#f6eadb", labels: "#e4ece8",
    healthcheck: "#f7e2e8", probes: "#f7e5d0", sidecars: "#e4e6f4", resources: "#e8ebd9",
}

export default function WebServerOnboardReview({blocks, isSubmitting, onBack, onOnboard}: Props) {
    const [isConfirming, setIsConfirming] = useState(false)
    const hasRisks = blocks.some((block) => block.status === unsupported)
    const visibleBlocks = blocks.filter((block) => block.status !== "ONBOARD_PREVIEW_STATUS_EPHEMERAL")

    return <div className={cls.Review}>
        <h3>Review onboarding</h3>
        <div className={cls.Headings}><strong>Current container</strong><strong>Vervonomicon</strong></div>
        <div className={cls.Blocks}>
            {visibleBlocks.map((block, index) => {
                const isMapped = block.status === mapped
                const isUnsupported = block.status === unsupported
                const color = colors[block.kind?.toLowerCase() ?? ""] ?? "#e5eaf0"
                const style = {"--block-color": color} as CSSProperties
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
        <div className={cls.Actions}>
            <Button onClick={onBack} disabled={isSubmitting}>Back</Button>
            <div className={cls.ConfirmAnchor}>
                <Button variant="primary" disabled={isSubmitting} onClick={() => hasRisks ? setIsConfirming(true) : onOnboard()}>
                    {hasRisks ? "Onboard with risks" : "Onboard"}
                </Button>
                {isConfirming && <div className={cls.Popover} role="dialog" aria-label="Onboarding risks">
                    <p>Some container settings are not supported and will not be carried over.</p>
                    <Button variant="primary" disabled={isSubmitting} onClick={onOnboard}>Accept risks and onboard</Button>
                </div>}
            </div>
        </div>
    </div>
}
