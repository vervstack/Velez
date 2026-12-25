import {useState} from "react"
import {Input} from "@vervstack/chures"

import {HaproxyEngine} from "@/processes/api/haproxy.ts"
import type {StepScreenProps} from "@/dialogs/StepsDialog/Step.ts"
import {validateInstanceName} from "@/processes/mappings/instanceName.ts"
import {type HaproxyWizardContext, isCouchdbEngine} from "@/dialogs/CreateHaproxyInstanceDialog/haproxyWizardContext.ts"
import cls from "@/dialogs/CreateHaproxyInstanceDialog/CreateHaproxyInstanceDialog.module.css"
import Choice from "@/components/base/Choice.tsx"
import BoxSelector from "@/widgets/BoxSelector/BoxSelector.tsx"
import PortExposure from "@/widgets/PortExposure/PortExposure.tsx"

export default function InstanceScreen(props: StepScreenProps<HaproxyWizardContext>) {
    const [isNameTouched, setIsNameTouched] = useState(false)
    const {name, box, port, isPortExposed, sidecarContainerId, engine, updateContext} = props
    const nameError = validateInstanceName(name.trim())
        || (isNameTouched && !name.trim() ? "Name is required" : undefined)

    function selectEngine(nextEngine: HaproxyEngine) {
        if (nextEngine !== engine) updateContext({engine: nextEngine, port: ""})
    }

    return (
        <div className={cls.Fields}>
            <div className={cls.Options} role="group" aria-label="Balancer type">
                <Choice title="PostgreSQL" sub="TCP balancer with pgsql-check" active={!isCouchdbEngine(engine)}
                        onClick={() => selectEngine(HaproxyEngine.HAPROXY_ENGINE_POSTGRES)}/>
                <Choice title="CouchDB" sub="HTTP balancer with /_up check" active={isCouchdbEngine(engine)}
                        onClick={() => selectEngine(HaproxyEngine.HAPROXY_ENGINE_COUCHDB)}/>
            </div>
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
