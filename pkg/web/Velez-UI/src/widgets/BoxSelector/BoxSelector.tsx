import cls from "@/widgets/BoxSelector/BoxSelector.module.css"
import Choice from "@/components/base/Choice.tsx"
import {BOX_OPTIONS, type Box, resolveBox} from "@/widgets/BoxSelector/processes/boxes.ts"

interface Props {
    value?: string
    onChange(box: Box): void
}

export default function BoxSelector({value, onChange}: Props) {
    const selectedBox = resolveBox(value)

    function renderChoice(option: Box) {
        function handleClick() {
            onChange(option)
        }

        return <Choice key={option} title={option} active={selectedBox === option} isToggle onClick={handleClick}/>
    }

    return (
        <div className={cls.BoxSelectorContainer} role="group" aria-label="Box">
            <span className={cls.FieldLabel}>Box</span>
            <div className={cls.ChoicesWrapper}>{BOX_OPTIONS.map(renderChoice)}</div>
        </div>
    )
}
