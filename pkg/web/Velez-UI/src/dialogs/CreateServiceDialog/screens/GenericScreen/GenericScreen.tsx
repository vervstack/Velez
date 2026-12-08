import {useEffect, useState} from "react"
import {useNavigate} from "react-router-dom"
import {useQueryClient} from "@tanstack/react-query"

import {validateDockerName} from "@/processes/mappings/instanceName.ts"
import cls from "@/dialogs/CreateServiceDialog/screens/GenericScreen/GenericScreen.module.css"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import useSettings from "@/app/settings/state.ts"
import {Routes} from "@/app/router/Routes.ts"
import {DeploySmerdStream} from "@/processes/api/velez.ts"
import {CreateSmerdReq} from "@/model/smerds/Smerds.ts"
import Button from "@/components/base/Button.tsx"
import Input from "@/components/base/Input.tsx"
import RegistryImagePicker from "@/components/RegistryImagePicker/RegistryImagePicker.tsx"
import AasHintBanner from "@/components/AasHintBanner/AasHintBanner.tsx"
import {aasHintOf} from "@/dialogs/CreateServiceDialog/processes/aasHint.ts"
import {ProductScreen} from "@/dialogs/CreateServiceDialog/processes/serviceScreen.ts"
import {deriveAppName} from "@/dialogs/CreateServiceDialog/screens/GenericScreen/processes/deriveAppName.ts"

interface Props {
    onBusyChange(isBusy: boolean): void
    onOpenScreen(screen: ProductScreen): void
}

export default function GenericScreen({onBusyChange, onOpenScreen}: Props) {
    const [gitRepo, setGitRepo] = useState("")
    const [name, setName] = useState("")
    const [isNameTouched, setIsNameTouched] = useState(false)
    const [nameEdited, setNameEdited] = useState(false)
    const [image, setImage] = useState("")
    const [creating, setCreating] = useState(false)
    const [isHintDismissed, setIsHintDismissed] = useState(false)

    const hint = aasHintOf(image)
    const nameError = validateDockerName(name.trim())

    const navigate = useNavigate()
    const queryClient = useQueryClient()
    const toaster = useToaster()
    const settings = useSettings()
    const {LockClosing, UnlockClosing, CloseDialog} = useDialog()

    useEffect(() => {
        onBusyChange(creating)
    }, [creating])

    function handleNameChange(v: string) {
        setName(v)
        setNameEdited(true)
    }

    function handleGitRepoChange(v: string) {
        setGitRepo(v)
        if (!nameEdited) {
            const derived = deriveAppName(v)
            if (derived) setName(derived)
        }
    }

    function handleOpenHint() {
        if (hint) onOpenScreen(hint.screen)
    }

    function handleDismissHint() {
        setIsHintDismissed(true)
    }

    function handleCreate() {
        const trimmedName = name.trim()
        const trimmedImage = image.trim()
        if (!trimmedName || !trimmedImage || nameError) return

        const req = new CreateSmerdReq()
        req.name = trimmedName
        req.imageName = trimmedImage
        req.gitRepoUrl = gitRepo.trim()

        let finalError = ""

        function onStatus(status: {error?: string}) {
            finalError = status.error || ""
        }

        setCreating(true)
        LockClosing()

        DeploySmerdStream(req, settings.initReq(), onStatus)
            .then(() => {
                if (finalError) {
                    throw new Error(finalError)
                }
                return queryClient.invalidateQueries({queryKey: ["smerds"]})
            })
            .then(() => {
                toaster.bake({title: "App created", description: trimmedName, level: "Info"})
                UnlockClosing()
                CloseDialog()
                navigate(Routes.Smerd + "/" + trimmedName)
            })
            .catch(toaster.catchGrpc)
            .finally(() => {
                UnlockClosing()
                setCreating(false)
            })
    }

    return (
        <div className={cls.GenericScreenContainer}>
            {hint && !isHintDismissed && (
                <AasHintBanner title={hint.title} onOpen={handleOpenHint} onDismiss={handleDismissHint}/>
            )}
            <div className={cls.FieldsWrapper}>
                <Input
                    label="Git repository"
                    inputValue={gitRepo}
                    onChange={handleGitRepoChange}
                    disabled={creating}
                />
                <Input label="Name" inputValue={name} onChange={handleNameChange} disabled={creating}
                       onLeave={() => setIsNameTouched(true)}
                       error={nameError || (isNameTouched && !name.trim() ? "Name is required" : undefined)}/>
                <RegistryImagePicker label="Image" value={image} onChange={setImage}/>
            </div>
            <div className={cls.ActionsRow}>
                <Button variant="secondary" onClick={CloseDialog} disabled={creating}>
                    Cancel
                </Button>
                <Button
                    variant="primary"
                    onClick={handleCreate}
                    disabled={creating || !name.trim() || !image.trim() || Boolean(nameError)}
                >
                    {creating ? "Creating…" : "Create app"}
                </Button>
            </div>
        </div>
    )
}
