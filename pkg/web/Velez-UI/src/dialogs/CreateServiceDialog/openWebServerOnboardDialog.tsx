import WebServerOnboardProgress from "@/dialogs/CreateServiceDialog/components/WebServerOnboardProgress/WebServerOnboardProgress.tsx"
import WebServerOnboardRiskConfirm from "@/dialogs/CreateServiceDialog/components/WebServerOnboardRiskConfirm/WebServerOnboardRiskConfirm.tsx"
import {
    areProbesReady,
    hasUnsupportedPreviewBlocks,
    initialWebServerOnboardContext,
    isDetailsReady,
    isReviewBusy,
    isReviewReady,
    type WebServerOnboardContext,
    type WebServerOnboardSelection,
} from "@/dialogs/CreateServiceDialog/processes/webServerOnboardContext.ts"
import WebServerDetailsStep from "@/dialogs/CreateServiceDialog/screens/WebServerOnboardSteps/WebServerDetailsStep.tsx"
import WebServerProbesStep from "@/dialogs/CreateServiceDialog/screens/WebServerOnboardSteps/WebServerProbesStep.tsx"
import WebServerReviewStep from "@/dialogs/CreateServiceDialog/screens/WebServerOnboardSteps/WebServerReviewStep.tsx"
import type {Step} from "@/dialogs/StepsDialog/Step.ts"
import {OpenWizardDialog} from "@/dialogs/StepsDialog/openWizardDialog.tsx"

export type {WebServerOnboardSelection} from "@/dialogs/CreateServiceDialog/processes/webServerOnboardContext.ts"

const STEPS: Step<WebServerOnboardContext>[] = [
    {name: "details", label: "Details", component: WebServerDetailsStep, canProceed: isDetailsReady},
    {name: "probes", label: "Health probes", component: WebServerProbesStep, canProceed: areProbesReady},
    {
        name: "review",
        label: "Review",
        nextLabel: "Onboard",
        component: WebServerReviewStep,
        canProceed: isReviewReady,
        isBusy: isReviewBusy,
    },
]

export function openWebServerOnboardDialog(selection?: WebServerOnboardSelection) {
    OpenWizardDialog<WebServerOnboardContext>({
        steps: STEPS,
        initialContext: initialWebServerOnboardContext(selection),
        header: {icon: "⇪", eyebrow: "Onboard WebServer", eyebrowDetail: selection?.containerName},
        railLabel: "Onboarding",
        size: "large",
        confirmFinish: WebServerOnboardRiskConfirm,
        shouldConfirmFinish: hasUnsupportedPreviewBlocks,
        finalStep: WebServerOnboardProgress,
    })
}
