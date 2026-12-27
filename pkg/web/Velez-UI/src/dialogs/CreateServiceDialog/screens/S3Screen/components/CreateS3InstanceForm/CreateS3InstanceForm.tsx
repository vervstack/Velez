import {useState} from "react"
import {Checkbox} from "@vervstack/chures"

import cls from "@/dialogs/CreateServiceDialog/screens/S3Screen/components/CreateS3InstanceForm/CreateS3InstanceForm.module.css"
import type {CreateS3InstanceRequest} from "@/app/api/velez/s3_api.pb"
import {validateDnsInstanceName} from "@/processes/mappings/instanceName.ts"
import Button from "@/components/base/Button.tsx"
import Choice from "@/components/base/Choice.tsx"
import Input from "@/components/base/Input.tsx"
import PortExposure from "@/widgets/PortExposure/PortExposure.tsx"
import {
    buildCreateS3InstanceRequest,
    LOCKED_REPLICATION_FACTOR,
} from "@/dialogs/CreateServiceDialog/screens/S3Screen/processes/buildCreateS3InstanceRequest.ts"

const BOX_OPTIONS = ["small", "medium", "large"] as const

const REPLICATION_HINT = "Locked to 1 — multi-node Garage clusters come later."

interface Props {
    isHidden: boolean

    onSubmit(req: CreateS3InstanceRequest): void
    onCancel(): void
}

export default function CreateS3InstanceForm({isHidden, onSubmit, onCancel}: Props) {
    const [name, setName] = useState("")
    const [isNameTouched, setIsNameTouched] = useState(false)
    const environment = ""
    const [box, setBox] = useState<string>("small")
    const [isPortExposed, setIsPortExposed] = useState(false)
    const [port, setPort] = useState("")
    const [isPortValid, setIsPortValid] = useState(true)
    const [region, setRegion] = useState("")
    const [isWebUiEnabled, setIsWebUiEnabled] = useState(false)




    const nameError = validateDnsInstanceName(name)
    const req = buildCreateS3InstanceRequest({name, environment, box, isPortExposed, port, region, isWebUiEnabled})



    function handleSubmit() {
        if (req && isPortValid) onSubmit(req)
    }

    function renderBoxChoice(option: string) {
        function handleClick() {
            setBox(option)
        }

        return <Choice key={option} title={option} active={box === option} onClick={handleClick}/>
    }

    return (
        <div className={cls.CreateS3InstanceFormContainer} hidden={isHidden}>
            <div className={cls.FieldsWrapper}>
                <Input label="Name" inputValue={name} onChange={setName}
                       onLeave={() => setIsNameTouched(true)}
                       error={nameError || (isNameTouched && !name.trim() ? "Name is required" : undefined)}/>

                <span className={cls.FieldLabel}>Box</span>
                <div className={cls.ChoiceRow}>
                    {BOX_OPTIONS.map(renderBoxChoice)}
                </div>

                <PortExposure
                    isExposed={isPortExposed}
                    value={port}
                    onExposureChange={setIsPortExposed}
                    onValueChange={setPort}
                        onValidityChange={setIsPortValid}
                />

                <Input label="Region" inputValue={region} onChange={setRegion} placeholder="garage"/>

                <Input
                    label="Replication factor"
                    inputValue={String(LOCKED_REPLICATION_FACTOR)}
                    disabled
                />
                <p className={cls.Description}>{REPLICATION_HINT}</p>

                <Checkbox label="Enable web UI" checked={isWebUiEnabled} onChange={setIsWebUiEnabled}/>
                <p className={cls.Description}>Deploys the garage-webui sidecar next to the instance.</p>
            </div>

            <div className={cls.ActionsRow}>
                <Button variant="secondary" onClick={onCancel}>Cancel</Button>
                <Button variant="primary" onClick={handleSubmit} disabled={!req || !isPortValid}>Create</Button>
            </div>
        </div>
    )
}
