import {KeyboardEvent, useEffect, useState} from "react"

import cls from "@/pages/container/components/ContainerLogsTab/ContainerLogsTab.module.css"
import {getLogLineKey, LogLine} from "@/processes/mappings/containerLogs.ts"
import ContainerLogDetailDrawer from
    "@/pages/container/components/ContainerLogDetailDrawer/ContainerLogDetailDrawer.tsx"
import ContainerLogsControls from "@/pages/container/components/ContainerLogsControls/ContainerLogsControls.tsx"
import useContainerLogsUrlState from "@/pages/container/components/ContainerLogsTab/useContainerLogsUrlState.ts"
import useContainerLogStream from "@/pages/container/components/ContainerLogsTab/useContainerLogStream.ts"
import LogViewport from "@/pages/container/components/ContainerLogsTab/LogViewport.tsx"

interface Props {
    containerId: string
}

export default function ContainerLogsTab({containerId}: Props) {
    const {state, setters} = useContainerLogsUrlState()
    const {tail, isFollow, isShowTimestamps, filter, linkedLineKey, isPanelOpen} = state
    const {setTail, setIsFollow, setIsShowTimestamps, setFilter, setLinkedLineKey, setIsPanelOpen} = setters
    const {lines, visibleLines, status, viewportRef, handleScroll, handleRetry} = useContainerLogStream({
        containerId,
        tail,
        isFollow,
        filter,
    })
    const [selectedId, setSelectedId] = useState<number | null>(null)
    const [panelLine, setPanelLine] = useState<LogLine | null>(null)

    useEffect(function restoreLinkedLine() {
        if (!linkedLineKey || lines.length === 0) return
        const linkedLine = lines.find(line => getLogLineKey(line) === linkedLineKey)
        if (!linkedLine) return
        setPanelLine(linkedLine)
        setSelectedId(linkedLine.id)
        setIsPanelOpen(true)
    }, [linkedLineKey, lines])

    function handleClosePanel() {
        setSelectedId(null)
        setPanelLine(null)
        setLinkedLineKey(null)
        setIsPanelOpen(false)
    }

    function handleSelect(line: LogLine) {
        if (isPanelOpen && selectedId === line.id) {
            handleClosePanel()
            return
        }
        setSelectedId(line.id)
        setPanelLine(line)
        setLinkedLineKey(getLogLineKey(line))
        setIsPanelOpen(true)
    }

    function handleTailChange(value: number) {
        handleClosePanel()
        setTail(value)
    }

    function handleFollowChange(value: boolean) {
        handleClosePanel()
        setIsFollow(value)
    }

    function handleKeyDown(e: KeyboardEvent<HTMLDivElement>) {
        if (e.key === "Escape" && isPanelOpen) handleClosePanel()
    }

    return (
        <div className={cls.ContainerLogsTabContainer} onKeyDown={handleKeyDown}>
            <ContainerLogsControls tail={tail} onTailChange={handleTailChange} isFollow={isFollow}
                onFollowChange={handleFollowChange} isShowTimestamps={isShowTimestamps}
                onShowTimestampsChange={setIsShowTimestamps} filter={filter} onFilterChange={setFilter}/>
            <div className={cls.Body}>
                <LogViewport {...{lines, visibleLines, status, viewportRef, handleScroll, handleRetry,
                    isShowTimestamps, filter, selectedId, handleSelect,
                    onScroll: handleScroll, onRetry: handleRetry}}/>
                {linkedLineKey && isPanelOpen && !panelLine && status !== "loading" && (
                    <div className={cls.EmptyMessage} role="status">Linked log line is outside the current tail.</div>
                )}
                <ContainerLogDetailDrawer line={panelLine} query={filter} isOpen={isPanelOpen}
                    onClose={handleClosePanel}/>
            </div>
        </div>
    )
}
