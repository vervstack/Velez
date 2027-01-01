import {useId, useMemo, useState} from "react"
import {AnimatePresence, motion, useReducedMotion} from "framer-motion"
import {Button as ChuresButton} from "@vervstack/chures"
import {useMutation} from "@tanstack/react-query"
import {parseGrpcError} from "@vervstack/chures"

import cls from "@/widgets/AvailableOnboardings/AvailableOnboardings.module.css"
import type {OnboardingCandidate} from "@/app/api/velez"
import Button from "@/components/base/Button.tsx"
import RocketIcon from "@/components/base/icons/RocketIcon.tsx"
import RefreshIcon from "@/components/base/icons/RefreshIcon.tsx"
import AnimatedList from "@/components/AnimatedList/AnimatedList.tsx"
import SkeletonLoader from "@/components/base/SkeletonLoader.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import {openOnboardDialog} from "@/dialogs/CreateServiceDialog/openOnboardDialog.tsx"
import {openOnboardS3InstanceDialog} from "@/dialogs/OnboardS3InstanceDialog/OnboardS3InstanceDialog.tsx"
import {openOnboardVcnNetworkDialog} from "@/dialogs/OnboardVcnNetworkDialog/OnboardVcnNetworkDialog.tsx"
import {useOnboardingNetworkLookup} from "@/processes/onboarding/useOnboardingNetworkLookup.ts"
import {FetchContainer} from "@/processes/api/velez.ts"
import {handleOnboardingError, useListOnboardingCandidatesQuery} from "@/processes/queries/services.ts"

const VISIBLE_LIMIT = 2

function candidateKey(candidate: OnboardingCandidate): string {
    return candidate.containerId ?? candidate.containerName ?? ""
}

interface Props {
    serviceType?: "headscale" | "s3" | "couchdb" | "clickhouse" | "redis"
    search?: string
}

export default function AvailableOnboardings({serviceType, search = ""}: Props) {
    const {sidecarNamesFor, sidecarContainersFor} = useOnboardingNetworkLookup()
    const headingId = useId()
    const extraId = `${headingId}-extra`
    const reduceMotion = useReducedMotion()
    const [isExpanded, setIsExpanded] = useState(false)
    const searchQuery = search.trim().toLowerCase()
    const isSearching = searchQuery !== ""
    const query = useListOnboardingCandidatesQuery()
    const candidates = useMemo(function filterCandidates() {
        return (query.data ?? []).filter(function matchesServiceType(candidate) {
            return serviceType
                ? candidate.serviceType === serviceType
                : candidate.serviceType !== "s3"
        })
    }, [query.data, serviceType])
    const matchedCandidates = useMemo(function filterBySearch() {
        if (!isSearching) return candidates
        return candidates.filter(function matchesSearch(candidate) {
            return [candidate.containerName, candidate.image, candidate.nodeName, candidate.serviceType]
                .some(field => (field ?? "").toLowerCase().includes(searchQuery))
        })
    }, [candidates, isSearching, searchQuery])
    const headCandidates = isSearching ? matchedCandidates : matchedCandidates.slice(0, VISIBLE_LIMIT)
    const extraCandidates = isSearching ? [] : matchedCandidates.slice(VISIBLE_LIMIT)
    const nameCounts = useMemo(function countNames() {
        const counts = new Map<string, number>()
        for (const {containerName} of candidates) {
            const name = containerName ?? ""
            counts.set(name, (counts.get(name) ?? 0) + 1)
        }
        return counts
    }, [candidates])
    const containerLookup = useMutation({
        async mutationFn(candidate: OnboardingCandidate) {
            if (!candidate.containerId) throw new Error("Missing container ID.")
            return FetchContainer(candidate.containerId)
        },
    })

    function handleRefresh() {
        void query.refetch()
    }

    function handleOnboard(candidate: OnboardingCandidate) {
        if (serviceType === "headscale" && candidate.serviceType === "headscale") {
            openOnboardVcnNetworkDialog(candidate)
            return
        }

        if (serviceType === "s3" && candidate.serviceType === "s3") {
            openOnboardS3InstanceDialog(candidate)
            return
        }

        containerLookup.mutate(candidate, {
            onSuccess(container) {
                openOnboardDialog(container, sidecarContainersFor(candidate.containerId))
            },
            onError(error) {
                handleOnboardingError(parseGrpcError(error).message)
            },
        })
    }

    function renderCandidate(candidate: OnboardingCandidate) {
        const {containerId, containerName, image, nodeName} = candidate
        const sidecars = sidecarNamesFor(containerId)
        const hasDuplicateName = (nameCounts.get(containerName ?? "") ?? 0) > 1
        const isSelected = containerLookup.variables?.containerId === containerId
        const isLoadingContainer = isSelected && containerLookup.isPending
        const hasLookupError = isSelected && containerLookup.isError

        return (
            <article className={cls.Row} key={containerId}>
                <strong className={cls.Name}>{containerName}</strong>
                <span className={cls.Image}>{image}</span>
                <span className={cls.Location}>
                    Node {nodeName || "—"}
                    {hasDuplicateName && containerId && ` · ID ${containerId.slice(0, 12)}`}
                </span>
                <div className={cls.Action}>
                    <Button size="action" leftIcon={<RocketIcon className={cls.ActionIcon}/>} disabled={containerLookup.isPending} onClick={() => handleOnboard(candidate)}>
                        {isLoadingContainer ? "Loading container…" : "Onboard"}
                    </Button>
                </div>
                {sidecars.length > 0 && (
                    <span className={cls.Sidecars}>
                        Sidecars sharing network: {sidecars.join(", ")} (onboarded together)
                    </span>
                )}
                {hasLookupError && (
                    <span className={cls.Error} role="alert">
                        Could not load container. {parseGrpcError(containerLookup.error).message}
                    </span>
                )}
            </article>
        )
    }

    function handleToggleExtra() {
        setIsExpanded(prev => !prev)
    }

    if (!query.isLoading && !query.isError && matchedCandidates.length === 0) return null

    return (
        <section className={cls.AvailableOnboardingsContainer} aria-labelledby={headingId}>
            <header className={cls.Header}>
                <h2 id={headingId}>Available onboardings</h2>
                <Button size="action" leftIcon={<RefreshIcon className={`${cls.ActionIcon} ${query.isFetching ? cls.Spin : ""}`}/>} onClick={handleRefresh} disabled={query.isFetching}>Refresh</Button>
            </header>
            {query.isLoading && (
                <div className={cls.Skeletons} role="status" aria-label="Loading available onboardings">
                    <SkeletonLoader shape="block" height="4rem"/>
                    <SkeletonLoader shape="block" height="4rem"/>
                </div>
            )}
            {query.isError && (
                <QueryErrorState message="Failed to load available onboardings." onRetry={handleRefresh}/>
            )}
            <AnimatedList items={headCandidates} getKey={candidateKey} renderItem={renderCandidate}/>
            {extraCandidates.length > 0 && (
                <>
                    <AnimatePresence initial={false}>
                        {isExpanded && (
                            <motion.div
                                id={extraId}
                                className={cls.ExtraWrap}
                                initial={{height: 0, opacity: 0}}
                                animate={{height: "auto", opacity: 1}}
                                exit={{height: 0, opacity: 0}}
                                transition={{duration: reduceMotion ? 0 : 0.22}}
                            >
                                <AnimatedList items={extraCandidates} getKey={candidateKey} renderItem={renderCandidate}/>
                            </motion.div>
                        )}
                    </AnimatePresence>
                    <ChuresButton
                        type="button"
                        variant="unstyled"
                        className={cls.AccordionTrigger}
                        aria-expanded={isExpanded}
                        aria-controls={extraId}
                        onClick={handleToggleExtra}
                    >
                        <span>{isExpanded ? "Show less" : `Show all (${matchedCandidates.length})`}</span>
                        <span className={cls.Chevron} data-open={isExpanded} aria-hidden="true">▾</span>
                    </ChuresButton>
                </>
            )}
        </section>
    )
}
