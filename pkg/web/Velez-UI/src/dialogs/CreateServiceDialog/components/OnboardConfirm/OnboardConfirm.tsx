import {useState} from "react"
import {ConfirmDialog} from "@vervstack/chures"

import RestartConfirm from "@/dialogs/CreateServiceDialog/components/RestartConfirm/RestartConfirm.tsx"
import RootSwitchConfirm from "@/dialogs/CreateServiceDialog/components/RootSwitchConfirm/RootSwitchConfirm.tsx"
import {
    hasOnboardRisks,
    isRootChanged,
    serviceNameOf,
    nameOfContainer,
    OnboardContext,
} from "@/dialogs/CreateServiceDialog/processes/onboardContext.ts"
import {ConfirmFinishProps} from "@/dialogs/StepsDialog/Step.ts"

export default function OnboardConfirm({context, onConfirm, onCancel}: ConfirmFinishProps<OnboardContext>) {
    const [isRiskAccepted, setIsRiskAccepted] = useState(false)

    function acceptRisks() {
        if (context.form?.isRecreating) {
            setIsRiskAccepted(true)
        } else {
            onConfirm()
        }
    }

    if (hasOnboardRisks(context) && !isRiskAccepted) {
        return (
            <ConfirmDialog
                danger
                title="Onboard with risks?"
                message={`Some settings of ${serviceNameOf(context)} are not supported and will not be carried over to the vervonomicon.`}
                confirmLabel="Accept risks and onboard"
                onConfirm={acceptRisks}
                onClose={onCancel}
            />
        )
    }

    if (isRootChanged(context)) {
        return (
            <RootSwitchConfirm
                oldRootName={nameOfContainer(context, context.container.id ?? "")}
                newRootName={nameOfContainer(context, context.roles.rootId)}
                onConfirm={onConfirm}
                onCancel={onCancel}
            />
        )
    }

    return (
        <RestartConfirm
            containerName={context.container.name}
            hasPublishedPorts={context.form?.hasPublishedPorts ?? false}
            onConfirm={onConfirm}
            onCancel={onCancel}
        />
    )
}
