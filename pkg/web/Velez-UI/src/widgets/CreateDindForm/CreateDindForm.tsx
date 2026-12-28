import {useEffect, useState} from "react"
import {Checkbox} from "@vervstack/chures"

import cls from "@/widgets/CreateDindForm/CreateDindForm.module.css"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import {useSysboxStatusQuery} from "@/processes/queries/settings.ts"
import {validateDnsInstanceName} from "@/processes/mappings/instanceName.ts"
import {CreateDindMutation} from "@/processes/queries/dinds.ts"
import Button from "@/components/base/Button.tsx"
import Input from "@/components/base/Input.tsx"
import {buildCreateDindRequest} from "@/widgets/CreateDindForm/processes/buildCreateDindRequest.ts"

const SYSBOX_DESCRIPTION =
    "Recommended for public repositories. Runs the Docker daemon without --privileged. " +
    "Turn off only for fully trusted private repositories — the daemon then runs privileged."
const SYSBOX_UNAVAILABLE_DESCRIPTION =
    "Sysbox is not installed on this host. Install sysbox-runc and check Settings → Sandbox to enable it."

interface Props {
    onCreated(name: string): void
    onCancel(): void
}

export default function CreateDindForm({onCreated, onCancel}: Props) {
    const [name, setName] = useState("")
    const [isNameTouched, setIsNameTouched] = useState(false)
    const environment = ""
    const sysboxStatus = useSysboxStatusQuery()
    const isSysboxAvailable = Boolean(sysboxStatus.data?.isRuntimeRegistered)
    const [isSysboxEnabled, setIsSysboxEnabled] = useState(false)

    const toaster = useToaster()
    const createDind = CreateDindMutation()
    const effectiveSysbox = isSysboxAvailable && isSysboxEnabled

    useEffect(() => {
        if (sysboxStatus.data) setIsSysboxEnabled(Boolean(sysboxStatus.data.isRuntimeRegistered))
    }, [sysboxStatus.data])

    const nameError = validateDnsInstanceName(name)
    const req = buildCreateDindRequest({name, environment, isSysboxEnabled: effectiveSysbox})

    function handleCreate() {
        if (!req) return

        createDind.mutateAsync(req)
            .then(function handleCreated() {
                toaster.bake({title: "Docker daemon created", description: req.name ?? "", level: "Info"})
                onCreated(req.name ?? "")
            })
            .catch(toaster.catchGrpc)
    }

    return (
        <div className={cls.CreateDindFormContainer}>
            <div className={cls.FieldsWrapper}>
                <Input
                    label="Name"
                    inputValue={name}
                    onChange={setName} onLeave={() => setIsNameTouched(true)}
                    disabled={createDind.isPending}
                    error={nameError || (isNameTouched && !name.trim() ? "Name is required" : undefined)}
                />
                <Checkbox
                    label="Sysbox isolation"
                    checked={effectiveSysbox}
                    onChange={setIsSysboxEnabled}
                    disabled={!isSysboxAvailable || createDind.isPending}
                />
                <p className={cls.Description}>
                    {sysboxStatus.isLoading || isSysboxAvailable
                        ? SYSBOX_DESCRIPTION
                        : SYSBOX_UNAVAILABLE_DESCRIPTION}
                </p>
            </div>

            <div className={cls.ActionsRow}>
                <Button variant="secondary" onClick={onCancel} disabled={createDind.isPending}>
                    Cancel
                </Button>
                <Button variant="primary" onClick={handleCreate} disabled={createDind.isPending || !req}>
                    {createDind.isPending ? "Creating…" : "Create"}
                </Button>
            </div>
        </div>
    )
}
