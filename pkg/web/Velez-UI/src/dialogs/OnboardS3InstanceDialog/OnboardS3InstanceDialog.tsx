import {useState, type FormEvent} from "react"
import {useMutation, useQuery, useQueryClient} from "@tanstack/react-query"
import {Button, Checkbox, Input, Loader} from "@vervstack/chures"

import cls from "@/dialogs/OnboardS3InstanceDialog/OnboardS3InstanceDialog.module.css"
import type {OnboardingCandidate} from "@/app/api/velez"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import SkeletonLoader from "@/components/base/SkeletonLoader.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import DialogShell from "@/components/DialogShell/DialogShell.tsx"
import {onboardS3Instance} from "@/dialogs/OnboardS3InstanceDialog/processes/onboardS3Instance.ts"
import {suggestInstanceName} from "@/dialogs/OnboardS3InstanceDialog/processes/suggestInstanceName.ts"
import {FetchContainer} from "@/processes/api/velez.ts"
import {validateInstanceName} from "@/processes/mappings/instanceName.ts"
import {CONTAINER_QUERY_KEY} from "@/processes/queries/containers.ts"
import {useNetworkStatusQuery} from "@/processes/queries/networks.ts"
import {S3_INSTANCES_QUERY_KEY} from "@/processes/queries/s3.ts"
import {handleOnboardingError, refreshOnboardingCandidates} from "@/processes/queries/services.ts"

interface Props {
    candidate: OnboardingCandidate
    onClose: () => void
}

export function openOnboardS3InstanceDialog(candidate: OnboardingCandidate) {
    const {OpenDialog, CloseDialog} = useDialog.getState()
    OpenDialog(<OnboardS3InstanceDialog key={candidate.containerId} candidate={candidate} onClose={CloseDialog}/>)
}

export default function OnboardS3InstanceDialog({candidate, onClose}: Props) {
    const {containerId = "", containerName = "", environment = ""} = candidate
    const [name, setName] = useState(suggestInstanceName(containerName))
    const [adminToken, setAdminToken] = useState("")
    const [hasConfirmedRecreation, setHasConfirmedRecreation] = useState(false)
    const [hasSubmitted, setHasSubmitted] = useState(false)
    const queryClient = useQueryClient()
    const statusQuery = useNetworkStatusQuery()
    const containerQuery = useQuery({
        queryKey: [...CONTAINER_QUERY_KEY, containerId, environment],
        queryFn: function loadContainer() {
            return FetchContainer(containerId, environment)
        },
        enabled: Boolean(containerId),
    })
    const onboarding = useMutation({mutationFn: onboardS3Instance, gcTime: 0})

    const instanceName = name.trim()
    const nameError = instanceName ? validateInstanceName(instanceName) : "Instance name is required."
    const hasContainerToken = Boolean(containerQuery.data?.env?.GARAGE_ADMIN_TOKEN)
    const isTokenRequired = containerQuery.isSuccess && !hasContainerToken
    const tokenError = isTokenRequired && !adminToken.trim() ? "Admin token is required." : undefined
    const isSingleNode = statusQuery.isSuccess && statusQuery.data.isClusterMode !== true
    const canSubmit = Boolean(containerId) && containerQuery.isSuccess && statusQuery.isSuccess &&
        (!isSingleNode || hasConfirmedRecreation)

    function handleSubmit(event: FormEvent<HTMLFormElement>) {
        event.preventDefault()
        setHasSubmitted(true)
        if (!canSubmit || nameError || tokenError || onboarding.isPending) return

        const {LockClosing, UnlockClosing} = useDialog.getState()
        LockClosing()
        void onboarding.mutateAsync({
            containerId,
            environment,
            s3: hasContainerToken ? {instanceName} : {instanceName, adminToken: adminToken.trim()},
        })
            .then(function handleOnboarded() {
                setAdminToken("")
                void refreshOnboardingCandidates()
                void queryClient.invalidateQueries({queryKey: S3_INSTANCES_QUERY_KEY})
            })
            .catch(function handleError(error: Error) { handleOnboardingError(error.message) })
            .finally(UnlockClosing)
    }

    function renderForm() {
        return (
            <form className={cls.Form} onSubmit={handleSubmit} noValidate>
                <Input label="Instance name" aria-label="Instance name" value={name} setValue={setName}
                       error={hasSubmitted || instanceName ? nameError : undefined} required autoFocus/>
                {containerQuery.isLoading && <SkeletonLoader shape="line"/>}
                {containerQuery.isError && (
                    <QueryErrorState message="Could not load the container." onRetry={containerQuery.refetch}/>
                )}
                {isTokenRequired && (
                    <Input label="Admin token" aria-label="Admin token" value={adminToken} setValue={setAdminToken}
                           type="password" autoComplete="off" error={hasSubmitted ? tokenError : undefined} required/>
                )}
                {statusQuery.isLoading && <SkeletonLoader shape="line"/>}
                {statusQuery.isError && (
                    <QueryErrorState message="Could not verify cluster mode." onRetry={statusQuery.refetch}/>
                )}
                {isSingleNode && (
                    <Checkbox
                        label={"Recreate this container under Velez management. " +
                            "Buckets, keys, objects, configuration, and data will be preserved."}
                        checked={hasConfirmedRecreation}
                        onChange={setHasConfirmedRecreation}
                    />
                )}
                {onboarding.isError && <p className={cls.Error} role="alert">{onboarding.error.message}</p>}
                <div className={cls.ActionsWrapper}>
                    <Button type="button" variant="secondary" onClick={onClose}>Cancel</Button>
                    <Button type="submit" variant="primary" disabled={!canSubmit}>Onboard</Button>
                </div>
            </form>
        )
    }

    function renderContent() {
        if (onboarding.isPending) return (
            <div className={cls.Status} role="status">
                <Loader size="sm"/>
                <span>Onboarding {instanceName}…</span>
            </div>
        )

        if (!onboarding.isSuccess) return renderForm()

        return (
            <>
                <p role="status">S3 instance {instanceName} onboarded.</p>
                <Button type="button" variant="primary" onClick={onClose}>Done</Button>
            </>
        )
    }

    return (
        <div className={cls.OnboardS3InstanceDialogContainer} role="dialog" aria-label="Onboard S3 instance">
            <DialogShell title="Onboard S3 instance" onClose={onboarding.isPending ? undefined : onClose}>
                {renderContent()}
            </DialogShell>
        </div>
    )
}
