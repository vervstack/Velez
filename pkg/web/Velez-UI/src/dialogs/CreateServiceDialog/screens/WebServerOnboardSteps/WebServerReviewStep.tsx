import {useEffect, useState} from "react"
import {Toggle, parseGrpcError} from "@vervstack/chures"

import SkeletonLoader from "@/components/base/SkeletonLoader.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import {
    previewRequestOf,
    serviceNameOf,
    type WebServerOnboardContext,
} from "@/dialogs/CreateServiceDialog/processes/webServerOnboardContext.ts"
import cls from "@/dialogs/CreateServiceDialog/screens/WebServerOnboardSteps/WebServerOnboardSteps.module.css"
import WebServerOnboardReview from "@/dialogs/CreateServiceDialog/screens/WebServerOnboardReview/WebServerOnboardReview.tsx"
import type {StepScreenProps} from "@/dialogs/StepsDialog/Step.ts"
import {webServerService} from "@/processes/api/webserver.ts"

export default function WebServerReviewStep(context: StepScreenProps<WebServerOnboardContext>) {
    const {preview, targetYaml, isPreviewLoading, previewError, restartNow, updateContext} = context
    const [attempt, setAttempt] = useState(0)

    useEffect(() => {
        let cancelled = false
        const request = previewRequestOf(context)

        updateContext({isPreviewLoading: true, previewError: ""})
        webServerService.getOnboardPreview(request)
            .then((response) => {
                if (cancelled) return
                updateContext({preview: response.blocks ?? [], targetYaml: response.targetYaml ?? "", isPreviewLoading: false})
            })
            .catch((err) => {
                if (cancelled) return
                const error = parseGrpcError(err)
                updateContext({isPreviewLoading: false, previewError: error.message})
            })

        return () => {
            cancelled = true
        }
        // Refetch only when the step remounts or the user retries.
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [attempt])

    if (isPreviewLoading && preview == null) {
        return <SkeletonLoader shape="block" height="12rem"/>
    }

    if (previewError) {
        return <QueryErrorState message={previewError} onRetry={() => setAttempt(attempt + 1)}/>
    }

    if (preview == null) return null

    return (
        <div className={`${cls.StepContainer} ${cls.Fill}`}>
            <WebServerOnboardReview blocks={preview} targetYaml={targetYaml}/>
            <div className={cls.RestartChoice}>
                <Toggle
                    checked={restartNow}
                    onChange={(restartNow) => updateContext({restartNow})}
                    label="Restart the WebServer container now"
                    labelPosition="right"
                />
                <p className={cls.Note}>
                    Restart now applies the adoption immediately. Restart later keeps the container untouched until the
                    adoption is applied manually; the service {serviceNameOf(context)} is registered either way.
                </p>
            </div>
        </div>
    )
}
