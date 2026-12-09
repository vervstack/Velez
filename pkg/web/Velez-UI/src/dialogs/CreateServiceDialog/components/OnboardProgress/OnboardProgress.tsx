import RegisterProgress from "@/dialogs/CreateServiceDialog/components/RegisterProgress/RegisterProgress.tsx"
import {OnboardContext} from "@/dialogs/CreateServiceDialog/processes/onboardContext.ts"
import {FinalStepProps} from "@/dialogs/StepsDialog/Step.ts"

export default function OnboardProgress({context, onBack}: FinalStepProps<OnboardContext>) {
    const request = context.form?.request
    if (!request) return null

    return <RegisterProgress request={{...request, previewToken: context.previewToken}} containerName={context.container.name} onBack={onBack}/>
}
