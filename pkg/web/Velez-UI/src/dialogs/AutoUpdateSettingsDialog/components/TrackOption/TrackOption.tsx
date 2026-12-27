import type {ReactNode} from "react"

import cls from "./TrackOption.module.css"
import {SelfUpgradeTrack} from "@/processes/queries/settings.ts"

interface Props {
    track: SelfUpgradeTrack
    selected: boolean
    disabled: boolean
    version: string
    caption: string
    icon: ReactNode
    onChange: (track: SelfUpgradeTrack) => void
}

export default function TrackOption({track, selected, disabled, version, caption, icon, onChange}: Props) {
    function handleClick() {
        onChange(track)
    }

    return (
        <button type="button" className={cls.TrackOptionContainer} role="radio" aria-label={`${version} ${caption}`} aria-checked={selected}
            disabled={disabled} onClick={handleClick}>
            {icon}
            <span className={cls.Text}>
                <span className={cls.Version}>{version}</span>
                <span className={cls.Caption}>{caption}</span>
            </span>
        </button>
    )
}
