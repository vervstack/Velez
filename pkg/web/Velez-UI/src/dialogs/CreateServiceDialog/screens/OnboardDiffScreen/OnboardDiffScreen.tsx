import {useEffect, useState} from "react"
import {parseGrpcError} from "@vervstack/chures"

import SkeletonLoader from "@/components/base/SkeletonLoader.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import type {OnboardContext} from "@/dialogs/CreateServiceDialog/processes/onboardContext.ts"
import WebServerOnboardReview from "@/dialogs/CreateServiceDialog/screens/WebServerOnboardReview/WebServerOnboardReview.tsx"
import cls from "@/dialogs/CreateServiceDialog/screens/WebServerOnboardSteps/WebServerOnboardSteps.module.css"
import type {StepScreenProps} from "@/dialogs/StepsDialog/Step.ts"
import {velezService} from "@/processes/api/velez.ts"

export default function OnboardDiffScreen({form, preview, targetYaml, isPreviewLoading, previewError, updateContext}: StepScreenProps<OnboardContext>) {
    const [attempt, setAttempt] = useState(0)
    const request = form?.request

    useEffect(() => {
        if (!request) return

        let isCancelled = false
        updateContext({preview: null, isPreviewLoading: true, previewError: ""})
        velezService.previewRegisterContainer({
            containerId: request.containerId,
            environment: request.environment,
            serviceName: request.serviceName,
            rootContainerId: request.rootContainerId,
            serviceContainerId: request.serviceContainerId,
            registerRequest: request,
        })
            .then((response) => {
                if (isCancelled) return
                if (!response.targetYaml || !response.previewToken) {
                    updateContext({isPreviewLoading: false, previewError: "The onboarding preview is unavailable."})
                    return
                }
                updateContext({
                    preview: response.blocks ?? [],
                    targetYaml: response.targetYaml ?? "",
                    previewToken: response.previewToken,
                    previewRequest: request,
                    isPreviewLoading: false,
                })
            })
            .catch((error) => {
                if (isCancelled) return
                updateContext({isPreviewLoading: false, previewError: parseGrpcError(error).message})
            })

        return () => { isCancelled = true }
    }, [attempt, request, updateContext])

    if (isPreviewLoading || (!preview && !previewError)) {
        return <SkeletonLoader shape="block" height="12rem"/>
    }

    if (previewError) {
        return <QueryErrorState message={previewError} onRetry={() => setAttempt(attempt + 1)}/>
    }

    return (
        <div className={`${cls.StepContainer} ${cls.Fill}`}>
            <WebServerOnboardReview blocks={preview ?? []} targetYaml={targetYaml ?? ""}/>
        </div>
    )
}
