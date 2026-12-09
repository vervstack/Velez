import type {DockerContainer} from "@/app/api/velez"
import OnboardConfirm from "@/dialogs/CreateServiceDialog/components/OnboardConfirm/OnboardConfirm.tsx"
import OnboardProgress from "@/dialogs/CreateServiceDialog/components/OnboardProgress/OnboardProgress.tsx"
import {
    hasOnboardRisks,
    initialOnboardContext,
    isDiffBusy,
    isDiffReady,
    isReviewReady,
    isTypeStepReady,
    OnboardContext,
} from "@/dialogs/CreateServiceDialog/processes/onboardContext.ts"
import OnboardContainersScreen
    from "@/dialogs/CreateServiceDialog/screens/OnboardContainersScreen/OnboardContainersScreen.tsx"
import OnboardDiffScreen from "@/dialogs/CreateServiceDialog/screens/OnboardDiffScreen/OnboardDiffScreen.tsx"
import OnboardReviewScreen from "@/dialogs/CreateServiceDialog/screens/OnboardReviewScreen/OnboardReviewScreen.tsx"
import OnboardTypeScreen from "@/dialogs/CreateServiceDialog/screens/OnboardTypeScreen/OnboardTypeScreen.tsx"
import {Step} from "@/dialogs/StepsDialog/Step.ts"
import {OpenWizardDialog} from "@/dialogs/StepsDialog/openWizardDialog.tsx"

function shouldConfirmOnboard(context: OnboardContext): boolean {
    return hasOnboardRisks(context) || (context.form?.isRecreating ?? true)
}

const STEPS: Step<OnboardContext>[] = [
    {name: "containers", label: "Containers", component: OnboardContainersScreen},
    {name: "type", label: "Type", component: OnboardTypeScreen, canProceed: isTypeStepReady},
    {
        name: "review",
        label: "Review",
        component: OnboardReviewScreen,
        canProceed: isReviewReady,
    },
    {
        name: "diff",
        label: "Vervonomicon",
        nextLabelFor: (context) => hasOnboardRisks(context) ? "Onboard with risks" : "Onboard",
        nextTooltipFor: (context) => hasOnboardRisks(context)
            ? "Some container settings have no equivalent in the vervonomicon." : undefined,
        component: OnboardDiffScreen,
        canProceed: isDiffReady,
        isBusy: isDiffBusy,
    },
]

export function openOnboardDialog(
    container: DockerContainer,
    networkMembers: DockerContainer[] = [],
    environment?: string,
): void {
    const context = initialOnboardContext(container, networkMembers)
    if (environment !== undefined) context.environment = environment

    OpenWizardDialog<OnboardContext>({
        steps: STEPS,
        initialContext: context,
        header: {icon: "⇪", eyebrow: "Onboard container", eyebrowDetail: container.name},
        railLabel: "Onboarding",
        size: "large",
        initialStepIndex: networkMembers.length > 0 ? 0 : 1,
        confirmFinish: OnboardConfirm,
        shouldConfirmFinish: shouldConfirmOnboard,
        finalStep: OnboardProgress,
    })
}
