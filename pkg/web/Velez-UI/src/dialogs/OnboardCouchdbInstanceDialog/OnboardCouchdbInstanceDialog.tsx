import {useState, type FormEvent} from "react"
import {useMutation, useQuery, useQueryClient} from "@tanstack/react-query"
import {Button, Checkbox, Input, Loader} from "@vervstack/chures"

import cls from "@/dialogs/OnboardS3InstanceDialog/OnboardS3InstanceDialog.module.css"
import type {OnboardingCandidate} from "@/app/api/velez"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import SkeletonLoader from "@/components/base/SkeletonLoader.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import DialogShell from "@/components/DialogShell/DialogShell.tsx"
import {onboardCouchdbInstance} from "@/dialogs/OnboardCouchdbInstanceDialog/processes/onboardCouchdbInstance.ts"
import {suggestInstanceName} from "@/dialogs/OnboardS3InstanceDialog/processes/suggestInstanceName.ts"
import {FetchContainer} from "@/processes/api/velez.ts"
import {validateInstanceName} from "@/processes/mappings/instanceName.ts"
import {CONTAINER_QUERY_KEY} from "@/processes/queries/containers.ts"
import {useNetworkStatusQuery} from "@/processes/queries/networks.ts"
import {COUCHDB_INSTANCES_QUERY_KEY} from "@/processes/queries/couchdb.ts"
import {handleOnboardingError, refreshOnboardingCandidates} from "@/processes/queries/services.ts"

interface Props {
    candidate: OnboardingCandidate
    onClose: () => void
}

export function openOnboardCouchdbInstanceDialog(candidate: OnboardingCandidate) {
    const {OpenDialog, CloseDialog} = useDialog.getState()
    OpenDialog(<OnboardCouchdbInstanceDialog key={candidate.containerId} candidate={candidate} onClose={CloseDialog}/>)
}

export default function OnboardCouchdbInstanceDialog({candidate, onClose}: Props) {
    const {containerId = "", containerName = "", environment = ""} = candidate
    const [name, setName] = useState(suggestInstanceName(containerName.replace(/^couchdb_/i, "") || "couchdb"))
    const [adminUsername, setAdminUsername] = useState("")
    const [adminPassword, setAdminPassword] = useState("")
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
    const onboarding = useMutation({mutationFn: onboardCouchdbInstance, gcTime: 0})

    const instanceName = name.trim()
    const nameError = instanceName ? validateInstanceName(instanceName) : "Instance name is required."
    const isUsernameRequired = containerQuery.isSuccess && !containerQuery.data?.env?.COUCHDB_USER
    const isPasswordRequired = containerQuery.isSuccess && !containerQuery.data?.env?.COUCHDB_PASSWORD
    const usernameError = isUsernameRequired && !adminUsername.trim() ? "Admin username is required." : undefined
    const passwordError = isPasswordRequired && !adminPassword ? "Admin password is required." : undefined
    const isSingleNode = statusQuery.isSuccess && statusQuery.data.isClusterMode !== true
    const canSubmit = Boolean(containerId) && containerQuery.isSuccess && statusQuery.isSuccess &&
        (!isSingleNode || hasConfirmedRecreation)

    function handleSubmit(event: FormEvent<HTMLFormElement>) {
        event.preventDefault()
        setHasSubmitted(true)
        if (!canSubmit || nameError || usernameError || passwordError || onboarding.isPending) return

        const {LockClosing, UnlockClosing} = useDialog.getState()
        LockClosing()
        void onboarding.mutateAsync({
            containerId,
            environment,
            couchdb: {instanceName, ...(isUsernameRequired && {adminUsername: adminUsername.trim()}),
                ...(isPasswordRequired && {adminPassword})},
        })
            .then(function handleOnboarded() {
                setAdminPassword("")
                void refreshOnboardingCandidates()
                void queryClient.invalidateQueries({queryKey: COUCHDB_INSTANCES_QUERY_KEY})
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
                {isUsernameRequired && (
                    <Input label="Admin username" aria-label="Admin username" value={adminUsername} setValue={setAdminUsername}
                           error={hasSubmitted ? usernameError : undefined} required/>
                )}
                {isPasswordRequired && (
                    <Input label="Admin password" aria-label="Admin password" value={adminPassword} setValue={setAdminPassword}
                           type="password" autoComplete="off" error={hasSubmitted ? passwordError : undefined} required/>
                )}
                {statusQuery.isLoading && <SkeletonLoader shape="line"/>}
                {statusQuery.isError && (
                    <QueryErrorState message="Could not verify cluster mode." onRetry={statusQuery.refetch}/>
                )}
                {isSingleNode && (
                    <Checkbox
                        label={"Recreate this container under Velez management. " +
                            "The container will be recreated using its current configuration."}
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
                <p role="status">CouchDB instance {instanceName} onboarded.</p>
                <Button type="button" variant="primary" onClick={onClose}>Done</Button>
            </>
        )
    }

    return (
        <div className={cls.OnboardS3InstanceDialogContainer} role="dialog" aria-label="Onboard CouchDB instance">
            <DialogShell title="Onboard CouchDB instance" onClose={onboarding.isPending ? undefined : onClose}>
                {renderContent()}
            </DialogShell>
        </div>
    )
}
