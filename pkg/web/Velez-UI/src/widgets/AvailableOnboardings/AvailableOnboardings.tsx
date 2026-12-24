import {useId, useMemo} from "react"
import {useMutation} from "@tanstack/react-query"
import {parseGrpcError} from "@vervstack/chures"

import cls from "@/widgets/AvailableOnboardings/AvailableOnboardings.module.css"
import type {OnboardingCandidate} from "@/app/api/velez"
import Button from "@/components/base/Button.tsx"
import SkeletonLoader from "@/components/base/SkeletonLoader.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import {openOnboardDialog} from "@/dialogs/CreateServiceDialog/openOnboardDialog.tsx"
import {openWebServerOnboardDialog} from "@/dialogs/CreateServiceDialog/openWebServerOnboardDialog.tsx"
import {openOnboardCouchdbInstanceDialog} from "@/dialogs/OnboardCouchdbInstanceDialog/OnboardCouchdbInstanceDialog.tsx"
import {openOnboardS3InstanceDialog} from "@/dialogs/OnboardS3InstanceDialog/OnboardS3InstanceDialog.tsx"
import {openOnboardVcnNetworkDialog} from "@/dialogs/OnboardVcnNetworkDialog/OnboardVcnNetworkDialog.tsx"
import {useOnboardingNetworkLookup} from "@/processes/onboarding/useOnboardingNetworkLookup.ts"
import {FetchContainer} from "@/processes/api/velez.ts"
import {handleOnboardingError, useListOnboardingCandidatesQuery} from "@/processes/queries/services.ts"

interface Props {
    serviceType?: "headscale" | "s3" | "couchdb"
}

export default function AvailableOnboardings({serviceType}: Props) {
    const {sidecarNamesFor} = useOnboardingNetworkLookup()
    const headingId = useId()
    const query = useListOnboardingCandidatesQuery()
    const candidates = useMemo(function filterCandidates() {
        return (query.data ?? []).filter(function matchesServiceType(candidate) {
            return serviceType
                ? candidate.serviceType === serviceType
                : candidate.serviceType !== "s3"
        })
    }, [query.data, serviceType])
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
            return FetchContainer(candidate.containerId, candidate.environment ?? "")
        },
    })

    function handleRefresh() {
        void query.refetch()
    }

    function handleOnboard(candidate: OnboardingCandidate) {
        if (candidate.serviceType === "headscale") {
            openOnboardVcnNetworkDialog(candidate)
            return
        }

        if (candidate.serviceType === "couchdb") {
            openOnboardCouchdbInstanceDialog(candidate)
            return
        }

        if (candidate.serviceType === "s3") {
            openOnboardS3InstanceDialog(candidate)
            return
        }

        if (candidate.serviceType === "webserver") {
            containerLookup.reset()
            openWebServerOnboardDialog({
                containerName: candidate.containerName ?? "",
                environment: candidate.environment ?? "",
            })
            return
        }

        containerLookup.mutate(candidate, {
            onSuccess(container) {
                openOnboardDialog(container, [], candidate.environment ?? "")
            },
            onError(error) {
                handleOnboardingError(parseGrpcError(error).message)
            },
        })
    }

    function renderCandidate(candidate: OnboardingCandidate) {
        const {containerId, containerName, image, nodeName, environment} = candidate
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
                    Node {nodeName || "—"} · Environment {environment || "Default"}
                    {hasDuplicateName && containerId && ` · ID ${containerId.slice(0, 12)}`}
                </span>
                <div className={cls.Action}>
                    <Button disabled={containerLookup.isPending} onClick={() => handleOnboard(candidate)}>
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

    if (!query.isLoading && !query.isError && candidates.length === 0) return null

    return (
        <section className={cls.AvailableOnboardingsContainer} aria-labelledby={headingId}>
            <header className={cls.Header}>
                <h2 id={headingId}>Available onboardings</h2>
                <Button sm onClick={handleRefresh} disabled={query.isFetching}>Refresh</Button>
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
            {candidates.map(renderCandidate)}
        </section>
    )
}
