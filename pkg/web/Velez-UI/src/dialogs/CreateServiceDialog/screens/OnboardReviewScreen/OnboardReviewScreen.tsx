import {useEffect, useRef, useState} from "react"
import {parseGrpcError} from "@vervstack/chures"

import cls from "@/dialogs/CreateServiceDialog/screens/OnboardReviewScreen/OnboardReviewScreen.module.css"
import {StepScreenProps} from "@/dialogs/StepsDialog/Step.ts"
import NetworkGroupList from "@/dialogs/CreateServiceDialog/components/NetworkGroupList/NetworkGroupList.tsx"
import {AdoptGroup, AdoptGroupContext} from "@/dialogs/CreateServiceDialog/hooks/AdoptGroup.ts"
import {
    githubRunnerOf,
    OnboardContext,
    OnboardFormState,
    runnerCredentialsSignature,
    selectedScreenOf,
    serviceContainerOf,
    serviceNameOf,
} from "@/dialogs/CreateServiceDialog/processes/onboardContext.ts"
import {registerPatternOf, runnerProviderOf} from "@/dialogs/CreateServiceDialog/processes/serviceScreen.ts"
import GenericAdoptScreen from "@/dialogs/CreateServiceDialog/screens/GenericAdoptScreen/GenericAdoptScreen.tsx"
import PostgresAdoptScreen from "@/dialogs/CreateServiceDialog/screens/PostgresAdoptScreen/PostgresAdoptScreen.tsx"
import CouchdbAdoptScreen from "@/dialogs/CreateServiceDialog/screens/CouchdbAdoptScreen/CouchdbAdoptScreen.tsx"
import ClickhouseAdoptScreen from "@/dialogs/CreateServiceDialog/screens/ClickhouseAdoptScreen/ClickhouseAdoptScreen.tsx"
import RedisAdoptScreen from "@/dialogs/CreateServiceDialog/screens/RedisAdoptScreen/RedisAdoptScreen.tsx"
import RegistryAdoptScreen from "@/dialogs/CreateServiceDialog/screens/RegistryAdoptScreen/RegistryAdoptScreen.tsx"
import RunnerAdoptScreen from "@/dialogs/CreateServiceDialog/screens/RunnerAdoptScreen/RunnerAdoptScreen.tsx"
import {runnersService} from "@/processes/api/runners.ts"

export default function OnboardReviewScreen(props: StepScreenProps<OnboardContext>) {
    const {updateContext, ...context} = props
    const screen = selectedScreenOf(context)
    const form = context.form
    const githubRunner = form ? githubRunnerOf(form) : undefined
    const [isCheckingCredentials, setIsCheckingCredentials] = useState(false)

    // Latest-form ref so an in-flight check merges its result into the
    // newest form state instead of clobbering edits made while it ran.
    const formRef = useRef(form)
    formRef.current = form
    const checkedSignatureRef = useRef(form?.credentialsChecked ?? "")

    function patchForm(partial: Partial<OnboardFormState>) {
        const current = formRef.current
        if (!current) return
        updateContext({form: {...current, ...partial}})
    }

    useEffect(() => {
        if (!form || !githubRunner || !githubRunner.target || !githubRunner.accessToken) {
            checkedSignatureRef.current = ""
            if (form?.credentialsError) patchForm({credentialsError: undefined})
            return
        }

        const signature = runnerCredentialsSignature(form)
        // Set at attempt time, not resolution time: edits to unrelated fields
        // must not retrigger a network call after a failure, and a stale
        // response must not patch a form that has since moved on.
        if (signature === checkedSignatureRef.current) return
        checkedSignatureRef.current = signature

        setIsCheckingCredentials(true)
        runnersService.validateRunnerCredentials({
            scope: githubRunner.scope,
            target: githubRunner.target,
            github: {accessToken: githubRunner.accessToken},
        })
            .then(() => {
                setIsCheckingCredentials(false)
                if (formRef.current && runnerCredentialsSignature(formRef.current) === signature) {
                    patchForm({credentialsChecked: signature, credentialsError: undefined})
                }
            })
            .catch((err) => {
                setIsCheckingCredentials(false)
                if (formRef.current && runnerCredentialsSignature(formRef.current) === signature) {
                    patchForm({credentialsError: parseGrpcError(err).message})
                }
            })
        // The signature covers scope/target/token; revalidate only when one changes.
         
    }, [form?.request])

    function handleServiceNameChange(name: string) {
        updateContext({serviceNameDraft: name})
    }

    const serviceContainer = serviceContainerOf(context)

    const group: AdoptGroup = {
        containers: context.containers,
        originalRootId: context.container.id ?? "",
        roles: context.roles,
        serviceName: serviceNameOf(context),
        environment: context.environment,
        blockReason: context.form?.blockReason,
        onServiceNameChange: handleServiceNameChange,
    }

    function handleFormChange(form: OnboardFormState) {
        updateContext({form})
    }

    function renderForm() {
        if (screen === "postgres") {
            return <PostgresAdoptScreen container={serviceContainer} onFormChange={handleFormChange}/>
        }
        if (screen === "couchdb") {
            return <CouchdbAdoptScreen container={serviceContainer} onFormChange={handleFormChange}/>
        }
        if (screen === "clickhouse") {
            return <ClickhouseAdoptScreen container={serviceContainer} onFormChange={handleFormChange}/>
        }
        if (screen === "redis") {
            return <RedisAdoptScreen container={serviceContainer} onFormChange={handleFormChange}/>
        }
        if (screen === "registry") {
            return <RegistryAdoptScreen container={serviceContainer} onFormChange={handleFormChange}/>
        }
        if (screen === "githubRunner" || screen === "gitlabRunner") {
            return (
                <RunnerAdoptScreen
                    container={serviceContainer}
                    initialProvider={runnerProviderOf(screen)}
                    onFormChange={handleFormChange}
                />
            )
        }
        return <GenericAdoptScreen container={serviceContainer} onFormChange={handleFormChange}/>
    }

    if (screen === undefined) return null

    return (
        <AdoptGroupContext.Provider value={group}>
            <div className={cls.OnboardReviewScreenContainer}>
                <div key={`${context.roles.rootId}:${serviceContainer.id ?? ""}`}>{renderForm()}</div>
                {form?.credentialsError && (
                    <p className={cls.CredentialsError} role="alert">{form.credentialsError}</p>
                )}
                {isCheckingCredentials && (
                    <p className={cls.CredentialsChecking}>Checking the GitHub token…</p>
                )}
                <section className={cls.ResultSection}>
                    <h3 className={cls.SectionTitle}>Result</h3>
                    <NetworkGroupList group={group} pattern={registerPatternOf(screen)} serviceScreen={screen}/>
                </section>
            </div>
        </AdoptGroupContext.Provider>
    )
}
