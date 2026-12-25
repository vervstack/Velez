import cls from "@/dialogs/CreateServiceDialog/components/OnboardConfirm/OnboardConfirm.module.css"
import Button from "@/components/base/Button.tsx"
import {IsStatefullModeEnabled} from "@/processes/queries/control_plane.ts"
import {
    hasOnboardRisks,
    isRootChanged,
    serviceNameOf,
    nameOfContainer,
    OnboardContext,
} from "@/dialogs/CreateServiceDialog/processes/onboardContext.ts"
import {restartMessage} from "@/dialogs/CreateServiceDialog/processes/restartMessage.ts"
import {rootSwitchMessage} from "@/dialogs/CreateServiceDialog/processes/rootSwitchMessage.ts"
import {ConfirmFinishProps} from "@/dialogs/StepsDialog/Step.ts"

export default function OnboardConfirm({context, onConfirm, onCancel}: ConfirmFinishProps<OnboardContext>) {
    const isClusterMode = IsStatefullModeEnabled()
    const hasRisks = hasOnboardRisks(context)
    const rootChanged = isRootChanged(context)

    return (
        <div className={cls.OnboardConfirmPanel} role="dialog" aria-label="Confirm onboarding">
            <h2 className={cls.Title}>{hasRisks ? "Onboard with risks?" : "Confirm onboarding"}</h2>
            {hasRisks && (
                <p className={cls.Message}>
                    Some settings of {serviceNameOf(context)} are not supported and have no vervonomicon equivalent.
                </p>
            )}
            {rootChanged && (
                <p className={cls.Message}>
                    {rootSwitchMessage({
                        oldRootName: nameOfContainer(context, context.container.id ?? ""),
                        newRootName: nameOfContainer(context, context.roles.rootId),
                        isClusterMode,
                    })}
                </p>
            )}
            <p className={cls.Message}>
                {restartMessage(context.container.name, context.form?.hasPublishedPorts ?? false)}
            </p>
            <div className={cls.Actions}>
                <Button variant="secondary" onClick={onCancel}>Cancel</Button>
                <Button variant={hasRisks ? "danger" : "primary"} onClick={onConfirm}>
                    {hasRisks ? "Accept risks and onboard" : "Onboard"}
                </Button>
            </div>
        </div>
    )
}
