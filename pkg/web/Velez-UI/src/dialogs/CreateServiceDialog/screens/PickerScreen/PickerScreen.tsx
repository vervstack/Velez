import cn from "classnames"

import cls from "@/dialogs/CreateServiceDialog/screens/PickerScreen/PickerScreen.module.css"
import Badge from "@/components/base/Badge.tsx"
import Button from "@/components/base/Button.tsx"
import Choice from "@/components/base/Choice.tsx"
import InfoMark from "@/components/base/InfoMark.tsx"
import {
    PRODUCT_CARDS,
    ProductCard,
    ProductScreen,
    ServiceScreen,
} from "@/dialogs/CreateServiceDialog/processes/serviceScreen.ts"

const DISABLED_NOTE = "Not available for existing containers yet"

export interface DisabledCardInfo {
    tooltip: string
    onSwitch?: () => void
}

interface Props {
    suggestedScreen?: ServiceScreen
    enabledScreens?: ProductScreen[]
    selectedScreen?: ProductScreen
    disabledInfo?: Partial<Record<ProductScreen, DisabledCardInfo>>
    onSelect(screen: ProductScreen): void
}

export default function PickerScreen({suggestedScreen, enabledScreens, selectedScreen, disabledInfo, onSelect}: Props) {
    function renderCard(card: ProductCard) {
        const isSuggested = card.screen === suggestedScreen
        const isDisabled = enabledScreens !== undefined && !enabledScreens.includes(card.screen)
        const info = disabledInfo?.[card.screen]
        const tooltip = isDisabled ? (info?.tooltip ?? DISABLED_NOTE) : ""
        const hasOverlay = isDisabled && (tooltip !== "" || Boolean(info?.onSwitch))

        function handleClick() {
            onSelect(card.screen)
        }

        const CardIcon = card.icon

        return (
            <div key={card.screen} className={cn(cls.CardWrapper, (hasOverlay || isSuggested) && cls.HasOverlay)}
                 title={tooltip || undefined}>
                <Choice
                    title={card.title}
                    sub={card.description}
                    icon={<CardIcon/>}
                    active={card.screen === selectedScreen}
                    isSuggested={isSuggested}
                    disabled={isDisabled}
                    onClick={handleClick}
                />
                {isSuggested && (
                    <span className={cls.SuggestedBadge}>
                        <Badge label="Suggested" dim="var(--cyan-dim)"/>
                    </span>
                )}
                {hasOverlay && (
                    <div className={cls.DisabledMeta}>
                        {tooltip && (
                            <div className={cls.InfoMarkWrapper}>
                                <InfoMark tooltip={tooltip}/>
                            </div>
                        )}
                        {info?.onSwitch && (
                            <Button variant="secondary" sm borderless onClick={info.onSwitch}>Switch</Button>
                        )}
                    </div>
                )}
            </div>
        )
    }

    return (
        <div className={cls.PickerScreenContainer}>
            {PRODUCT_CARDS.map(renderCard)}
        </div>
    )
}
