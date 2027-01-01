import type {ReactNode} from "react"

import cls from "@/widgets/service/ObservabilityConnectionSection/ObservabilityConnectionSection.module.css"
import SkeletonLoader from "@/components/base/SkeletonLoader.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"

interface Props {
    isLoading: boolean
    isError: boolean
    errorMessage: string
    onRetry(): void
    children: ReactNode
}

export default function ConnectionQueryState({isLoading, isError, errorMessage, onRetry, children}: Props) {
    if (isLoading) {
        return (
            <div className={cls.Skeletons} aria-busy="true">
                <SkeletonLoader shape="line" height="1.25rem"/>
                <SkeletonLoader shape="line" height="1.25rem"/>
            </div>
        )
    }

    if (isError) {
        return <QueryErrorState message={errorMessage} onRetry={onRetry}/>
    }

    return <>{children}</>
}
