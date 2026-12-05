import {RefObject, UIEvent} from "react"

import cls from "@/pages/container/components/ContainerLogsTab/ContainerLogsTab.module.css"
import {LogLine} from "@/processes/mappings/containerLogs.ts"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import ContainerLogLine from "@/pages/container/components/ContainerLogLine/ContainerLogLine.tsx"
import LogSkeleton from "@/pages/container/components/ContainerLogsTab/LogSkeleton.tsx"

interface Props {
    lines: LogLine[]
    visibleLines: LogLine[]
    status: "loading" | "live" | "ended" | "error"
    viewportRef: RefObject<HTMLDivElement>
    onScroll: (event: UIEvent<HTMLDivElement>) => void
    onRetry: () => void
    isShowTimestamps: boolean
    filter: string
    selectedId: number | null
    handleSelect: (line: LogLine) => void
}

export default function LogViewport(props: Props) {
    const {lines, visibleLines, status, viewportRef, onScroll, onRetry} = props
    if (status === "error") {
        return <QueryErrorState message="Failed to stream container logs." onRetry={onRetry}/>
    }
    return (
        <div ref={viewportRef} className={cls.Viewport} onScroll={onScroll}>
            {status === "loading" && lines.length === 0 && <LogSkeleton/>}
            {lines.length === 0 && status !== "loading" && <div className={cls.EmptyMessage}>No logs.</div>}
            {lines.length > 0 && visibleLines.length === 0 && (
                <div className={cls.EmptyMessage}>No matching lines.</div>
            )}
            {props.visibleLines.map(line => (
                <ContainerLogLine key={line.id} line={line} isShowTimestamp={props.isShowTimestamps}
                    query={props.filter} isSelected={line.id === props.selectedId} onSelect={props.handleSelect}/>
            ))}
        </div>
    )
}
