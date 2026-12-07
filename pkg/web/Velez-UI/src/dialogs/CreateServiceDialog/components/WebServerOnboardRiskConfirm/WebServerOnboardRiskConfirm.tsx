import {ConfirmDialog} from "@vervstack/chures"

import {serviceNameOf, type WebServerOnboardContext} from "@/dialogs/CreateServiceDialog/processes/webServerOnboardContext.ts"
import type {ConfirmFinishProps} from "@/dialogs/StepsDialog/Step.ts"

export default function WebServerOnboardRiskConfirm({context, onConfirm, onCancel}: ConfirmFinishProps<WebServerOnboardContext>) {
    return (
        <ConfirmDialog
            danger
            title="Onboard with risks?"
            message={`Some settings of ${serviceNameOf(context)} are not supported and will not be carried over to the vervonomicon.`}
            confirmLabel="Accept risks and onboard"
            onConfirm={onConfirm}
            onClose={onCancel}
        />
    )
}
