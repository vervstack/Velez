import {UIEvent, useEffect, useLayoutEffect, useMemo, useRef, useState} from "react"

import type {WatchContainerLogsResponse} from "@/app/api/velez"
import {WatchContainerLogsStream} from "@/processes/api/velez.ts"
import {
    appendLogLines,
    filterLogLines,
    LogLine,
    MAX_LOG_LINES,
    toLogLine,
} from "@/processes/mappings/containerLogs.ts"

type StreamStatus = "loading" | "live" | "ended" | "error"

const FLUSH_INTERVAL_MS = 100
const BOTTOM_THRESHOLD_PX = 24

export default function useContainerLogStream({
    containerId,
    tail,
    isFollow,
    filter,
}: {
    containerId: string
    tail: number
    isFollow: boolean
    filter: string
}) {
    const [lines, setLines] = useState<LogLine[]>([])
    const [status, setStatus] = useState<StreamStatus>("loading")
    const [attempt, setAttempt] = useState(0)
    const viewportRef = useRef<HTMLDivElement>(null)
    const isPinnedRef = useRef(true)

    useEffect(function openLogStream() {
        const controller = new AbortController()
        let buffer: LogLine[] = []
        let timer = 0
        let nextId = 0

        setLines([])
        setStatus("loading")

        function flush() {
            window.clearTimeout(timer)
            timer = 0
            if (buffer.length === 0) return
            const batch = buffer
            buffer = []
            setLines(prev => appendLogLines(prev, batch, MAX_LOG_LINES))
            setStatus(prev => prev === "loading" ? "live" : prev)
        }

        function handleLine(response: WatchContainerLogsResponse) {
            buffer.push(toLogLine(response, nextId++))
            if (timer === 0) timer = window.setTimeout(flush, FLUSH_INTERVAL_MS)
        }

        WatchContainerLogsStream({id: containerId, tail, isFollow}, handleLine, controller.signal)
            .then(function handleClosed() {
                if (controller.signal.aborted) return
                flush()
                setStatus("ended")
            })
            .catch(function handleFailed() {
                if (controller.signal.aborted) return
                flush()
                setStatus("error")
            })

        return function closeLogStream() {
            controller.abort()
            window.clearTimeout(timer)
        }
    }, [containerId, tail, isFollow, attempt])

    const visibleLines = useMemo(function applyFilter() {
        return filterLogLines(lines, filter)
    }, [lines, filter])

    useLayoutEffect(function followBottom() {
        const viewport = viewportRef.current
        if (viewport && isPinnedRef.current) viewport.scrollTop = viewport.scrollHeight
    }, [visibleLines])

    const isViewportMounted = status !== "error"

    useEffect(function keepPinnedOnResize() {
        const viewport = viewportRef.current
        if (!viewport) return
        const observer = new ResizeObserver(function repin() {
            if (isPinnedRef.current) viewport.scrollTop = viewport.scrollHeight
        })
        observer.observe(viewport)
        return function stopObserving() {
            observer.disconnect()
        }
    }, [isViewportMounted])

    function handleScroll(e: UIEvent<HTMLDivElement>) {
        const el = e.currentTarget
        isPinnedRef.current = el.scrollHeight - el.scrollTop - el.clientHeight < BOTTOM_THRESHOLD_PX
    }

    function handleRetry() {
        isPinnedRef.current = true
        setAttempt(prev => prev + 1)
    }

    return {lines, visibleLines, status, viewportRef, handleScroll, handleRetry}
}
