import {useState, type FormEvent} from "react"
import {useQuery} from "@tanstack/react-query"
import {Button, Checkbox, Input, Loader} from "@vervstack/chures"

import type {OnboardingCandidate} from "@/app/api/velez"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import SkeletonLoader from "@/components/base/SkeletonLoader.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import DialogShell from "@/components/DialogShell/DialogShell.tsx"
import cls from "@/dialogs/OnboardVcnNetworkDialog/OnboardVcnNetworkDialog.module.css"
import {suggestHeadscaleUrl} from "@/dialogs/OnboardVcnNetworkDialog/processes/headscaleUrl.ts"
import {FetchContainer} from "@/processes/api/velez.ts"
import {validateInstanceName} from "@/processes/mappings/instanceName.ts"
import {CONTAINER_QUERY_KEY} from "@/processes/queries/containers.ts"
import {useNetworkStatusQuery} from "@/processes/queries/networks.ts"
import {handleOnboardingError, refreshOnboardingCandidates} from "@/processes/queries/services.ts"
import {useCreateVcnNetworkMutation} from "@/processes/queries/vcn.ts"

interface Props {
    candidate: OnboardingCandidate
    onClose: () => void
}

export function openOnboardVcnNetworkDialog(candidate: OnboardingCandidate) {
    const {OpenDialog, CloseDialog} = useDialog.getState()
    OpenDialog(<OnboardVcnNetworkDialog key={candidate.containerId} candidate={candidate} onClose={CloseDialog}/>)
}

export default function OnboardVcnNetworkDialog({candidate, onClose}: Props) {
    const {containerId = "", environment = "", nodeName} = candidate
    const [name, setName] = useState(candidate.containerName ?? "")
    const [editedUrl, setEditedUrl] = useState<string>()
    const [hasConfirmedRecreation, setHasConfirmedRecreation] = useState(false)
    const [hasSubmitted, setHasSubmitted] = useState(false)
    const statusQuery = useNetworkStatusQuery()
    const containerQuery = useQuery({
        queryKey: [...CONTAINER_QUERY_KEY, containerId, environment],
        queryFn: function loadContainer() {
            return FetchContainer(containerId, environment)
        },
        enabled: Boolean(containerId),
    })
    const createNetwork = useCreateVcnNetworkMutation()

    const url = editedUrl ?? (containerQuery.data ? suggestHeadscaleUrl(
        containerQuery.data, nodeName, window.location.hostname,
    ) : "")
    const nameError = name.trim() ? validateInstanceName(name) : "Network name is required."
    const urlError = url.trim() ? undefined : "Headscale URL is required."
    const isSingleNode = statusQuery.isSuccess && statusQuery.data.isClusterMode !== true
    const canSubmit = Boolean(containerId) && statusQuery.isSuccess && (!isSingleNode || hasConfirmedRecreation)

    function handleSubmit(event: FormEvent<HTMLFormElement>) {
        event.preventDefault()
        setHasSubmitted(true)
        if (!canSubmit || nameError || urlError || createNetwork.isPending) return

        const {LockClosing, UnlockClosing} = useDialog.getState()
        LockClosing()
        void createNetwork.mutateAsync({name: name.trim(), onboard: {containerId, url: url.trim()}})
            .then(function handleCreated() {
                void refreshOnboardingCandidates()
            })
            .catch(function handleError(error: Error) {
                handleOnboardingError(error.message)
            })
            .finally(UnlockClosing)
    }

    function renderContent() {
        if (createNetwork.isPending) {
            return (
                <div className={cls.Status} role="status">
                    <Loader size="sm"/>
                    <span>Onboarding {name.trim()}…</span>
                </div>
            )
        }

        if (createNetwork.isSuccess) {
            return (
                <>
                    <p role="status">Network {createNetwork.data.network?.name ?? name.trim()} created.</p>
                    <Button type="button" variant="primary" onClick={onClose}>Done</Button>
                </>
            )
        }

        return (
            <form className={cls.Form} onSubmit={handleSubmit}>
                <Input label="Network name" aria-label="Network name" value={name} setValue={setName}
                       error={hasSubmitted || name.trim() ? nameError : undefined} autoFocus/>
                <Input label="Headscale URL" aria-label="Headscale URL" value={url} setValue={setEditedUrl}
                       error={hasSubmitted ? urlError : undefined} placeholder="http://headscale.example.com:8080"/>
                {containerQuery.isLoading && <SkeletonLoader shape="line"/>}
                {containerQuery.isError && (
                    <QueryErrorState message="Could not load the container ports." onRetry={containerQuery.refetch}/>
                )}
                {statusQuery.isLoading && <SkeletonLoader shape="line"/>}
                {statusQuery.isError && (
                    <QueryErrorState message="Could not verify cluster mode." onRetry={statusQuery.refetch}/>
                )}
                {isSingleNode && (
                    <Checkbox
                        label={"Recreate this container under Velez management. " +
                            "Data, configuration, and volumes will be preserved."}
                        checked={hasConfirmedRecreation}
                        onChange={setHasConfirmedRecreation}
                    />
                )}
                {createNetwork.isError && <p className={cls.Error} role="alert">{createNetwork.error.message}</p>}
                <div className={cls.ActionsWrapper}>
                    <Button type="button" variant="secondary" onClick={onClose}>Cancel</Button>
                    <Button type="submit" variant="primary" disabled={!canSubmit}>Onboard</Button>
                </div>
            </form>
        )
    }

    return (
        <div className={cls.OnboardVcnNetworkDialogContainer} role="dialog" aria-label="Onboard Headscale">
            <DialogShell title="Onboard Headscale" onClose={createNetwork.isPending ? undefined : onClose}>
                {renderContent()}
            </DialogShell>
        </div>
    )
}
