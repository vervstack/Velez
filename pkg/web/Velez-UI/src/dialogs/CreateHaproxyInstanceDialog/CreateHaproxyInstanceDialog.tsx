import CreateHaproxyProgress
    from "@/dialogs/CreateHaproxyInstanceDialog/CreateHaproxyProgress/CreateHaproxyProgress.tsx"
import InstanceScreen from "@/dialogs/CreateHaproxyInstanceDialog/InstanceScreen/InstanceScreen.tsx"
import BackendsScreen from "@/dialogs/CreateHaproxyInstanceDialog/BackendsScreen.tsx"
import VcnSetupScreen from "@/dialogs/CreateHaproxyInstanceDialog/VcnSetupScreen/VcnSetupScreen.tsx"
import {
    canProceedFromBackends,
    canProceedFromInstance,
    type HaproxyWizardContext,
    initialContext,
} from "@/dialogs/CreateHaproxyInstanceDialog/haproxyWizardContext.ts"
import type {Step} from "@/dialogs/StepsDialog/Step.ts"
import {OpenWizardDialog} from "@/dialogs/StepsDialog/openWizardDialog.tsx"

const STEPS: Step<HaproxyWizardContext>[] = [
    {name: "instance", label: "Instance", component: InstanceScreen, canProceed: canProceedFromInstance},
    {name: "vcn", label: "VCN setup", component: VcnSetupScreen, isNextHidden: true,
        isBusy: (context) => context.isBootstrapping},
    {name: "backends", label: "Backends", nextLabel: "Create", component: BackendsScreen,
        canProceed: canProceedFromBackends},
]

export function openCreateHaproxyInstanceDialog() {
    OpenWizardDialog({
        steps: STEPS,
        initialContext,
        railLabel: "Onboarding",
        header: {icon: "⇄", eyebrow: "Create HAProxy instance", eyebrowDetail: "Load balancer"},
        finalStep: CreateHaproxyProgress,
    })
}
