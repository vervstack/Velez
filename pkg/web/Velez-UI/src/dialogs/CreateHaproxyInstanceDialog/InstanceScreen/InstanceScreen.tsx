import {useState} from "react"
import {Input} from "@vervstack/chures"

import type {StepScreenProps} from "@/dialogs/StepsDialog/Step.ts"
import {validateInstanceName} from "@/processes/mappings/instanceName.ts"
import type {HaproxyWizardContext} from "@/dialogs/CreateHaproxyInstanceDialog/haproxyWizardContext.ts"
import cls from "@/dialogs/CreateHaproxyInstanceDialog/CreateHaproxyInstanceDialog.module.css"
import BoxSelector from "@/widgets/BoxSelector/BoxSelector.tsx"
import PortExposure from "@/widgets/PortExposure/PortExposure.tsx"

export default function InstanceScreen(props: StepScreenProps<HaproxyWizardContext>) {
    const [isNameTouched, setIsNameTouched] = useState(false)
    const {name, box, port, isPortExposed, sidecarContainerId, updateContext} = props
    const nameError = validateInstanceName(name.trim())
        || (isNameTouched && !name.trim() ? "Name is required" : undefined)

    return (
        <div className={cls.Fields}>
            <Input label="Name" value={name} setValue={(value) => updateContext({name: value})}
                   error={nameError}
                   onBlur={() => setIsNameTouched(true)} disabled={Boolean(sidecarContainerId)}/>
            <BoxSelector value={box} onChange={(value) => updateContext({box: value})}/>
            <PortExposure isExposed={isPortExposed} value={port} disabled={Boolean(sidecarContainerId)}
                          onExposureChange={(value) => updateContext({isPortExposed: value})}
                          onValueChange={(value) => updateContext({port: value, isPortValid: value === ""})}
                          onValidityChange={(isPortValid) => updateContext({isPortValid})}/>
        </div>
    )
}
