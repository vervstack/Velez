import {useEffect, useMemo, useState} from "react"

import {validateDockerName, validateInstanceName} from "@/processes/mappings/instanceName.ts"
import cls from "@/dialogs/CreateServiceDialog/components/AdoptForm/AdoptForm.module.css"
import type {DockerContainer} from "@/app/api/velez"
import {useEnvironmentStore} from "@/app/hooks/environment/Environment.ts"
import {useAdoptGroup} from "@/dialogs/CreateServiceDialog/hooks/AdoptGroup.ts"
import {IsStatefullModeEnabled} from "@/processes/queries/control_plane.ts"
import Input from "@/components/base/Input.tsx"
import BindMountLinks from "@/dialogs/CreateServiceDialog/components/BindMountLinks/BindMountLinks.tsx"
import ElevatedAccessAllow
    from "@/dialogs/CreateServiceDialog/components/ElevatedAccessAllow/ElevatedAccessAllow.tsx"
import ElevatedAccessChips
    from "@/dialogs/CreateServiceDialog/components/ElevatedAccessChips/ElevatedAccessChips.tsx"
import ImageVersionPicker from "@/dialogs/CreateServiceDialog/components/ImageVersionPicker/ImageVersionPicker.tsx"
import NoPortsNotice from "@/dialogs/CreateServiceDialog/components/NoPortsNotice/NoPortsNotice.tsx"
import PgLoginFields from "@/dialogs/CreateServiceDialog/components/PgLoginFields/PgLoginFields.tsx"
import PortMappingTable from "@/dialogs/CreateServiceDialog/components/PortMappingTable/PortMappingTable.tsx"
import RegistryLoginFields from "@/dialogs/CreateServiceDialog/components/RegistryLoginFields/RegistryLoginFields.tsx"
import RestartNotice from "@/dialogs/CreateServiceDialog/components/RestartNotice/RestartNotice.tsx"
import RunnerFields from "@/dialogs/CreateServiceDialog/components/RunnerFields/RunnerFields.tsx"
import type {OnboardFormState} from "@/dialogs/CreateServiceDialog/processes/onboardContext.ts"
import {isGenericOnly, roleIdsOf, serviceIdOf} from "@/dialogs/CreateServiceDialog/processes/registerRoles.ts"
import {elevatedAccessStateOf} from "@/dialogs/CreateServiceDialog/processes/elevatedAccess.ts"
import {currentTagOf, repositoryOf} from "@/dialogs/CreateServiceDialog/processes/imageVersion.ts"
import {bindMountsOf, resolveLinks} from "@/dialogs/CreateServiceDialog/processes/bindMounts.ts"
import CouchdbLoginFields from "@/dialogs/CreateServiceDialog/components/CouchdbLoginFields/CouchdbLoginFields.tsx"
import {
    buildRegisterContainerRequest,
    RegisterPattern,
    RunnerForm,
} from "@/dialogs/CreateServiceDialog/processes/buildRegisterContainerRequest.ts"
import {
    hasVolumes,
    parsePortMappingRows,
    PortMappingRow,
    portMappingRowsOf,
} from "@/dialogs/CreateServiceDialog/processes/portMapping.ts"

const BLOCK_REASON = "Allow elevated access to onboard this container."

interface Props {
    container: DockerContainer
    pattern: RegisterPattern
    isPgLoginRequired?: boolean
    isCouchdbUsernameRequired?: boolean
    isCouchdbPasswordRequired?: boolean
    initialCouchdbUsername?: string
    initialCouchdbPassword?: string
    isRegistryLoginRequired?: boolean
    initialRunner?: RunnerForm
    isRegistrationTokenFound?: boolean
    onFormChange(form: OnboardFormState): void
}

export default function AdoptForm({
    container,
    pattern,
    isPgLoginRequired = false,
    isCouchdbUsernameRequired = false,
    isCouchdbPasswordRequired = false,
    initialCouchdbUsername = "",
    initialCouchdbPassword = "",
    isRegistryLoginRequired = false,
    initialRunner,
    isRegistrationTokenFound = false,
    onFormChange,
}: Props) {
    const group = useAdoptGroup()
    const [isNameTouched, setIsNameTouched] = useState(false)
    const [localServiceName, setLocalServiceName] = useState(container.name ?? "")
    const [linkOverrides, setLinkOverrides] = useState<Record<string, string>>({})
    const [keptOverrides, setKeptOverrides] = useState<Record<string, boolean>>({})
    const [isElevatedAccessAllowed, setIsElevatedAccessAllowed] = useState(false)
    const [portValidity, setPortValidity] = useState<Record<number, {port: string, isValid: boolean}>>({})
    const [portRows, setPortRows] = useState<PortMappingRow[]>(() => portMappingRowsOf(container))
    const [superuser, setSuperuser] = useState("")
    const [password, setPassword] = useState("")
    const [couchdbUsername, setCouchdbUsername] = useState(initialCouchdbUsername)
    const [couchdbPassword, setCouchdbPassword] = useState(initialCouchdbPassword)
    const [registryUsername, setRegistryUsername] = useState("")
    const [registryPassword, setRegistryPassword] = useState("")
    const [runner, setRunner] = useState<RunnerForm | undefined>(initialRunner)
    const [imageDraft, setImageDraft] = useState(() => repositoryOf(container.imageName ?? ""))
    const [tagDraft, setTagDraft] = useState(() => currentTagOf(container.imageName ?? ""))

    const environment = useEnvironmentStore((state) => group?.environment ?? state.selectedEnvironment)
    const isClusterMode = IsStatefullModeEnabled()

    const serviceName = group ? group.serviceName : localServiceName
    const setServiceName = group ? group.onServiceNameChange : setLocalServiceName
    const originalRootId = container.id ?? ""
    const isRolesChanged = group ? isGenericOnly(group.roles, originalRootId) : false
    const roleIds = group ? roleIdsOf(group.roles, originalRootId) : {}
    const isRecreating = !isClusterMode || Boolean(roleIds.rootContainerId)
    const serviceContainer = group?.containers.find((member) => member.id === serviceIdOf(group.roles)) ?? container
    const isLinkingShown = !isRolesChanged || isClusterMode

    const links = useMemo(
        () => resolveLinks(bindMountsOf(serviceContainer), serviceName, linkOverrides, keptOverrides),
        [serviceContainer, serviceName, linkOverrides, keptOverrides],
    )
    const elevatedAccess = elevatedAccessStateOf(serviceContainer, isRecreating, isElevatedAccessAllowed)
    const isElevatedAccessSent = elevatedAccess.isAllowRequired && isElevatedAccessAllowed
    const blockReason = elevatedAccess.isBlocked ? BLOCK_REASON : undefined
    const parsedPorts = useMemo(() => parsePortMappingRows(portRows), [portRows])

    const hasPublishedPorts = portRows.length > 0
    const isPortsEditable = !isClusterMode && hasPublishedPorts && !isRolesChanged
    const isRowsInvalid = isPortsEditable && parsedPorts === null
    const hasUncheckedPorts = isPortsEditable && portRows.some((row, index) => {
        if (!row.isExported || row.newHost === "") return false
        const result = portValidity[index]
        return !result || result.port !== row.newHost || !result.isValid
    })

    const couchdbBareName = serviceName.trim().replace(/^couchdb_/i, "")
    const isCouchdbNameInvalid = pattern === "couchdb" &&
        (!couchdbBareName || validateInstanceName(couchdbBareName) !== undefined)
    const isCouchdbCredentialsMissing = pattern === "couchdb" &&
        ((isCouchdbUsernameRequired && !couchdbUsername.trim()) ||
            (isCouchdbPasswordRequired && !couchdbPassword))

    const currentRepo = repositoryOf(container.imageName ?? "")
    const currentTag = currentTagOf(container.imageName ?? "")
    const isImageEdited = imageDraft.trim() !== currentRepo || tagDraft.trim() !== currentTag
    const isImageInvalid = !isRolesChanged && !imageDraft.trim()

    const request = useMemo(() => {
        if (isRowsInvalid || hasUncheckedPorts || elevatedAccess.isBlocked || isCouchdbNameInvalid ||
            isImageInvalid || isCouchdbCredentialsMissing || (isLinkingShown && links.some((link) =>
                !link.isKeptAsBind && (!link.volumeName.trim() || validateDockerName(link.volumeName.trim()))))) return null

        return buildRegisterContainerRequest({
            containerId: container.id ?? "",
            environment,
            serviceName,
            pattern,
            pgLogin: isPgLoginRequired ? {superuser, password} : undefined,
            couchdbLogin: pattern === "couchdb" ? {username: couchdbUsername, password: couchdbPassword} : undefined,
            registryLogin: isRegistryLoginRequired
                ? {username: registryUsername, password: registryPassword}
                : undefined,
            runner,
            links,
            isClusterMode,
            isKeepingPorts: false,
            ports: isPortsEditable ? (parsedPorts ?? []) : [],
            imageName: isImageEdited ? imageDraft.trim() : undefined,
            imageTag: isImageEdited && tagDraft.trim() ? tagDraft.trim() : undefined,
            isElevatedAccessAllowed: isElevatedAccessSent,
            ...roleIds,
        })
    }, [container.id, environment, serviceName, pattern, isPgLoginRequired, superuser, password,
        isCouchdbNameInvalid, isCouchdbCredentialsMissing, couchdbUsername, couchdbPassword,
        roleIds.rootContainerId, roleIds.serviceContainerId, isRegistryLoginRequired, registryUsername,
        registryPassword, runner, links, isClusterMode, isPortsEditable, parsedPorts, isRowsInvalid, hasUncheckedPorts,
        imageDraft, tagDraft, isImageEdited, isImageInvalid, elevatedAccess.isBlocked, isElevatedAccessSent, isLinkingShown])

    function handleVolumeNameChange(destination: string, volumeName: string) {
        setLinkOverrides({...linkOverrides, [destination]: volumeName})
    }

    function handleKeptChange(destination: string, isKept: boolean) {
        setKeptOverrides({...keptOverrides, [destination]: isKept})
    }

    useEffect(() => {
        onFormChange({request, isRecreating, hasPublishedPorts, blockReason})
    }, [request, isRecreating, hasPublishedPorts, blockReason])

    return (
        <div className={cls.AdoptFormContainer}>
            <div className={cls.FieldsWrapper}>
                {!isRolesChanged && (
                    <ImageVersionPicker
                        image={imageDraft}
                        tag={tagDraft}
                        onImageChange={setImageDraft}
                        onTagChange={setTagDraft}
                    />
                )}
                <ElevatedAccessChips access={serviceContainer.elevatedAccess} isRecreating={isRecreating}/>
                {elevatedAccess.isAllowRequired && (
                    <ElevatedAccessAllow
                        repository={repositoryOf(serviceContainer.imageName ?? "")}
                        isChecked={isElevatedAccessAllowed}
                        onChange={setIsElevatedAccessAllowed}
                    />
                )}
                <div className={cls.NarrowField}>
                    <Input label="Service name" inputValue={serviceName} onChange={setServiceName}
                           onLeave={() => setIsNameTouched(true)}
                           error={isNameTouched && !serviceName.trim() ? "Service name is required" : undefined}/>
                </div>
                {isPgLoginRequired && (
                    <PgLoginFields
                        superuser={superuser}
                        password={password}
                        onSuperuserChange={setSuperuser}
                        onPasswordChange={setPassword}
                    />
                )}
                {pattern === "couchdb" && (
                    <CouchdbLoginFields
                        username={couchdbUsername}
                        password={couchdbPassword}
                        onUsernameChange={setCouchdbUsername}
                        onPasswordChange={setCouchdbPassword}
                    />
                )}
                {isRegistryLoginRequired && (
                    <RegistryLoginFields
                        username={registryUsername}
                        password={registryPassword}
                        onUsernameChange={setRegistryUsername}
                        onPasswordChange={setRegistryPassword}
                    />
                )}
                {runner && (
                    <RunnerFields
                        form={runner}
                        isRegistrationTokenFound={isRegistrationTokenFound}
                        onChange={setRunner}
                    />
                )}
                {isLinkingShown && links.length > 0 && (
                    <BindMountLinks
                        links={links}
                        onVolumeNameChange={handleVolumeNameChange}
                        onKeptChange={handleKeptChange}
                    />
                )}
                {isPortsEditable && (
                    <PortMappingTable
                        rows={portRows}
                        hasVolumes={hasVolumes(container)}
                        isInvalid={isRowsInvalid}
                        onRowsChange={setPortRows}
                        onPortValidityChange={(index, port, isValid) => setPortValidity((previous) => ({
                            ...previous, [index]: {port, isValid},
                        }))}
                    />
                )}
                {!isRolesChanged && !hasPublishedPorts && <NoPortsNotice/>}
                <RestartNotice isClusterMode={!isRecreating}/>
            </div>
        </div>
    )
}
