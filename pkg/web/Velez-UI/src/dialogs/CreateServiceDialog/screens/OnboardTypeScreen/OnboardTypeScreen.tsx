import {useEffect} from "react"

import cls from "@/dialogs/CreateServiceDialog/screens/OnboardTypeScreen/OnboardTypeScreen.module.css"
import {StepScreenProps} from "@/dialogs/StepsDialog/Step.ts"
import {
    enabledScreensOf,
    OnboardContext,
    packCandidateForScreen,
    selectedScreenOf,
    serviceContainerOf,
    serviceTypeScreenOf,
} from "@/dialogs/CreateServiceDialog/processes/onboardContext.ts"
import {pickService} from "@/dialogs/CreateServiceDialog/processes/registerRoles.ts"
import {
    ADOPTABLE_SCREENS,
    PRODUCT_CARDS,
    ProductScreen,
    serviceTypeLabel,
} from "@/dialogs/CreateServiceDialog/processes/serviceScreen.ts"
import PickerScreen, {DisabledCardInfo} from "@/dialogs/CreateServiceDialog/screens/PickerScreen/PickerScreen.tsx"

export default function OnboardTypeScreen(props: StepScreenProps<OnboardContext>) {
    const {updateContext, goToStep, ...context} = props
    const selectedScreen = selectedScreenOf(context)
    const enabledScreens = enabledScreensOf(context)
    const suggestedScreen = serviceTypeScreenOf(context)
    const serviceContainer = serviceContainerOf(context)

    useEffect(() => {
        if (selectedScreen !== context.screen) {
            updateContext({screen: selectedScreen})
        }
    }, [selectedScreen, context.screen, updateContext])

    function handleSelect(screen: ProductScreen) {
        updateContext({screen})
    }

    function handleSwitchService(containerId: string, screen: ProductScreen) {
        const roles = pickService(context.roles, containerId)
        updateContext({roles, screen, form: undefined})
        goToStep?.(0)
    }

    const disabledInfo: Partial<Record<ProductScreen, DisabledCardInfo>> = {}

    for (const card of PRODUCT_CARDS) {
        if (enabledScreens.includes(card.screen) || !(ADOPTABLE_SCREENS as string[]).includes(card.screen)) continue

        const candidate = packCandidateForScreen(context, card.screen)
        if (!candidate) {
            const available = suggestedScreen ? `Generic and ${serviceTypeLabel(suggestedScreen)}` : "Generic"
            disabledInfo[card.screen] = {
                tooltip: `Only ${available} is available for the service container ${serviceContainer.name ?? ""}`,
            }
            continue
        }

        const candidateId = candidate.id ?? ""
        const switchedContext = {...context, roles: pickService(context.roles, candidateId)}
        const canSwitch = enabledScreensOf(switchedContext).includes(card.screen)

        disabledInfo[card.screen] = {
            tooltip: `This type is available if you switch service container to ${candidate.name ?? ""}`,
            onSwitch: canSwitch ? () => handleSwitchService(candidateId, card.screen) : undefined,
        }
    }

    return (
        <div className={cls.OnboardTypeScreenContainer}>
            <p className={cls.Note}>
                Type is matched to the service container: <strong>{serviceContainer.name}</strong>.
            </p>
            <PickerScreen
                suggestedScreen={suggestedScreen}
                enabledScreens={enabledScreens}
                selectedScreen={selectedScreen}
                disabledInfo={disabledInfo}
                onSelect={handleSelect}
            />
        </div>
    )
}
