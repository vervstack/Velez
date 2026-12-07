import {useEffect, useState} from "react"
import {parseGrpcError} from "@vervstack/chures"

import type {OnboardWebServerResponse} from "@/app/api/velez/webserver_api.pb"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import {
    onboardRequestOf,
    serviceNameOf,
    type WebServerOnboardContext,
} from "@/dialogs/CreateServiceDialog/processes/webServerOnboardContext.ts"
import type {FinalStepProps} from "@/dialogs/StepsDialog/Step.ts"
import {webServerService} from "@/processes/api/webserver.ts"
import {handleOnboardingError, refreshOnboardingCandidates} from "@/processes/queries/services.ts"
import {refreshWebServers} from "@/processes/queries/webserver.ts"
import TaskProgressScreen from "@/widgets/TaskProgressScreen/TaskProgressScreen.tsx"

export default function WebServerOnboardProgress({context, onClose, onBack}: FinalStepProps<WebServerOnboardContext>) {
    const toaster = useToaster()
    const {LockClosing, UnlockClosing, CloseDialog} = useDialog()
    const [task, setTask] = useState<OnboardWebServerResponse | null | undefined>(undefined)

    useEffect(() => {
        LockClosing()
        return UnlockClosing
    }, [LockClosing, UnlockClosing])

    useEffect(() => {
        webServerService.onboardWebServer(onboardRequestOf(context))
            .then(async (response) => {
                if (response.action) {
                    setTask(response)
                    return
                }
                await handleTaskDone()
                toaster.bake({title: "WebServer onboarded", description: serviceNameOf(context), level: "Info"})
                CloseDialog()
            })
            .catch((err) => {
                const error = parseGrpcError(err)
                handleOnboardingError(error.message)
                toaster.catchGrpc(error)
                onBack?.()
            })
        // The onboarding request is sent exactly once when the final step opens.
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [])

    async function handleTaskDone() {
        await Promise.all([refreshWebServers(), refreshOnboardingCandidates()])
    }

    function handleClose() {
        UnlockClosing()
        onClose()
    }

    function handleTaskBack() {
        setTask(null)
        onBack?.()
    }

    if (!task) return null

    return (
        <TaskProgressScreen
            title="Onboarding WebServer"
            metaLine={serviceNameOf(context)}
            start={() => Promise.resolve(task)}
            onTaskDone={handleTaskDone}
            onClose={handleClose}
            onBack={handleTaskBack}
            onError={handleOnboardingError}
        />
    )
}
