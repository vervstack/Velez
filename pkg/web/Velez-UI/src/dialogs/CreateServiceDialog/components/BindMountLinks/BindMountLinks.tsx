import {Checkbox} from "@vervstack/chures"

import {validateDockerName} from "@/processes/mappings/instanceName.ts"
import cls from "@/dialogs/CreateServiceDialog/components/BindMountLinks/BindMountLinks.module.css"
import Input from "@/components/base/Input.tsx"
import {isSystemPath, ResolvedLink} from "@/dialogs/CreateServiceDialog/processes/bindMounts.ts"

const HINT = "Host directories stay bound directly by default. Enable the flag to back the same host directory " +
    "with a named volume (nothing is copied). System paths always stay binds."

interface Props {
    links: ResolvedLink[]
    onVolumeNameChange(destination: string, volumeName: string): void
    onKeptChange(destination: string, isKept: boolean): void
}

export default function BindMountLinks({links, onVolumeNameChange, onKeptChange}: Props) {
    function renderLink(link: ResolvedLink) {
        function handleVolumeName(volumeName: string) {
            onVolumeNameChange(link.destination, volumeName)
        }

        function handleCreateVolume(createVolume: boolean) {
            onKeptChange(link.destination, !createVolume)
        }

        const isCreatingVolume = !link.isKeptAsBind
        const nameError = link.volumeName.trim()
            ? validateDockerName(link.volumeName.trim()) : "Volume name is required"

        return (
            <div key={link.destination} className={cls.Row}>
                <span className={cls.Path}>{link.destination}</span>
                <span className={cls.Path}>{link.source}</span>
                <div className={cls.FlagCell}>
                    <Checkbox checked={isCreatingVolume} disabled={isSystemPath(link.source)}
                              onChange={handleCreateVolume}/>
                    {isCreatingVolume && (
                        <Input label="Volume name" inputValue={link.volumeName} onChange={handleVolumeName}
                               error={nameError}/>
                    )}
                </div>
            </div>
        )
    }

    return (
        <div className={cls.BindMountLinksContainer}>
            <span className={cls.Title}>Bind mounts</span>
            <div className={cls.Grid}>
                <span className={cls.ColumnTitle}>Container path</span>
                <span className={cls.ColumnTitle}>Host path</span>
                <span className={cls.ColumnTitle}>Create named volume</span>
                {links.map(renderLink)}
            </div>
            <span className={cls.Hint}>{HINT}</span>
        </div>
    )
}
