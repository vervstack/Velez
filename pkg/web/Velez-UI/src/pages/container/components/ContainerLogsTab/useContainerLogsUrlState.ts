import {useEffect, useState} from "react"
import {useSearchParams} from "react-router-dom"

const DEFAULT_TAIL = 500

export default function useContainerLogsUrlState() {
    const [searchParams, setSearchParams] = useSearchParams()
    const [tail, setTail] = useState(() => parseTail(searchParams.get("tail")))
    const [isFollow, setIsFollow] = useState(() => searchParams.get("follow") !== "false")
    const [isShowTimestamps, setIsShowTimestamps] = useState(() => searchParams.get("ts") === "true")
    const [filter, setFilter] = useState(() => searchParams.get("filter") ?? "")
    const [linkedLineKey, setLinkedLineKey] = useState<string | null>(() => searchParams.get("line"))
    const [isPanelOpen, setIsPanelOpen] = useState(() => searchParams.has("line"))

    useEffect(function syncViewStateToUrl() {
        setSearchParams(current => {
            const next = new URLSearchParams(current)
            next.set("tail", String(tail))
            next.set("follow", String(isFollow))
            next.set("ts", String(isShowTimestamps))
            if (filter) next.set("filter", filter)
            else next.delete("filter")
            if (isPanelOpen && linkedLineKey) next.set("line", linkedLineKey)
            else next.delete("line")
            return next
        }, {replace: true})
    }, [tail, isFollow, isShowTimestamps, filter, isPanelOpen, linkedLineKey, setSearchParams])

    return {
        state: {tail, isFollow, isShowTimestamps, filter, linkedLineKey, isPanelOpen},
        setters: {setTail, setIsFollow, setIsShowTimestamps, setFilter, setLinkedLineKey, setIsPanelOpen},
    }
}

function parseTail(value: string | null): number {
    if (!value) return DEFAULT_TAIL
    const parsed = Number(value)
    return Number.isInteger(parsed) && parsed > 0 ? parsed : DEFAULT_TAIL
}
