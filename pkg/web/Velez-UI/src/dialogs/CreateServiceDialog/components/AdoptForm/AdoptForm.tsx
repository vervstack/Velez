import {useEffect, useMemo, useState} from "react"

import {validateDockerName, validateInstanceName} from "@/processes/mappings/instanceName.ts"
import cls from "@/dialogs/CreateServiceDialog/components/AdoptForm/AdoptForm.module.css"
import type {DockerContainer} from "@/app/api/velez"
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
import {roleIdsOf, serviceIdOf} from "@/dialogs/CreateServiceDialog/processes/registerRoles.ts"
import {elevatedAccessStateOf} from "@/dialogs/CreateServiceDialog/processes/elevatedAccess.ts"
import {currentTagOf, repositoryOf} from "@/dialogs/CreateServiceDialog/processes/imageVersion.ts"
import {bindMountsOf, resolveLinks} from "@/dialogs/CreateServiceDialog/processes/bindMounts.ts"
import CouchdbLoginFields from "@/dialogs/CreateServiceDialog/components/CouchdbLoginFields/CouchdbLoginFields.tsx"
import ClickhouseLoginFields from "@/dialogs/CreateServiceDialog/components/ClickhouseLoginFields/ClickhouseLoginFields.tsx"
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

function mergedPortRows(members: DockerContainer[]): PortMappingRow[] {
    const seen = new Set<string>()
    const rows: PortMappingRow[] = []

    for (const member of members) {
        for (const row of portMappingRowsOf(member)) {
            const key = `${row.protocol}:${row.containerPort}`
            if (seen.has(key)) continue
            seen.add(key)
            rows.push(row)
        }
    }

    return rows
}

interface Props {
    container: DockerContainer
    pattern: RegisterPattern
    isPgLoginRequired?: boolean
    isCouchdbUsernameRequired?: boolean
    isCouchdbPasswordRequired?: boolean
    initialCouchdbUsername?: string
    initialCouchdbPassword?: string
    initialClickhouseUsername?: string
    initialClickhousePassword?: string
    initialRedisPassword?: string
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
    initialClickhouseUsername = "default",
    initialClickhousePassword = "",
    initialRedisPassword = "",
    isRegistryLoginRequired = false,
    initialRunner,
    isRegistrationTokenFound = false,
    onFormChange,
}: Props) {
    const group = useAdoptGroup()
    const [isNameTouched, setIsNameTouched] = useState(false)
    const [localServiceName, setLocalServiceName] = useState(container.name ?? "")
    const [linkOverrides, setLinkOverrides] = useState<Record<string, Record<string, string>>>({})
    const [keptOverrides, setKeptOverrides] = useState<Record<string, Record<string, boolean>>>({})
    const [isElevatedAccessAllowed, setIsElevatedAccessAllowed] = useState(false)
    const [portValidity, setPortValidity] = useState<Record<number, {port: string, isValid: boolean}>>({})
    const [portRows, setPortRows] = useState<PortMappingRow[]>(() => {
        if (!group) return mergedPortRows([container])
        const roleIds = roleIdsOf(group.roles, group.originalRootId)
        if (!roleIds.rootContainerId && !roleIds.serviceContainerId) return mergedPortRows([container])
        const rootMember = group.containers.find((member) => member.id === group.roles.rootId) ?? container
        const serviceMember = group.containers.find((member) => member.id === serviceIdOf(group.roles)) ?? container
        return mergedPortRows(rootMember.id === serviceMember.id ? [serviceMember] : [rootMember, serviceMember])
    })
    const [superuser, setSuperuser] = useState("")
    const [password, setPassword] = useState("")
    const [couchdbUsername, setCouchdbUsername] = useState(initialCouchdbUsername)
    const [couchdbPassword, setCouchdbPassword] = useState(initialCouchdbPassword)
    const [clickhouseUsername, setClickhouseUsername] = useState(initialClickhouseUsername)
    const [clickhousePassword, setClickhousePassword] = useState(initialClickhousePassword)
    const [redisPassword, setRedisPassword] = useState(initialRedisPassword)
    const [registryUsername, setRegistryUsername] = useState("")
    const [registryPassword, setRegistryPassword] = useState("")
    const [runner, setRunner] = useState<RunnerForm | undefined>(initialRunner)
    const [imageDraft, setImageDraft] = useState(() => repositoryOf(container.imageName ?? ""))
    const [tagDraft, setTagDraft] = useState(() => currentTagOf(container.imageName ?? ""))

    const environment = ""
    const isClusterMode = IsStatefullModeEnabled()

    const serviceName = group ? group.serviceName : localServiceName
    const setServiceName = group ? group.onServiceNameChange : setLocalServiceName
    const originalRootId = group?.originalRootId ?? (container.id ?? "")
    const roleIds = group ? roleIdsOf(group.roles, originalRootId) : {}
    const isRoleChange = Boolean(roleIds.rootContainerId || roleIds.serviceContainerId)
    const isRecreating = !isClusterMode || Boolean(roleIds.rootContainerId)
    const serviceContainer = group?.containers.find((member) => member.id === serviceIdOf(group.roles)) ?? container

    const memberLinksList = useMemo(() => {
        const rootMember = group?.containers.find((member) => member.id === group.roles.rootId) ?? serviceContainer
        const showAllMembers = isRoleChange && !isClusterMode
        const members = showAllMembers
            ? [rootMember, ...(serviceContainer.id !== rootMember.id ? [serviceContainer] : [])]
            : [serviceContainer]

        return members.map((member) => {
            const id = member.id ?? ""
            const resolved = resolveLinks(
                bindMountsOf(member), serviceName, linkOverrides[id] ?? {}, keptOverrides[id] ?? {},
            )
            return {
                member,
                links: resolved.map((link) => showAllMembers ? {...link, containerId: id} : link),
            }
        })
    }, [group?.containers, group?.roles.rootId, isRoleChange, isClusterMode, serviceContainer, serviceName, linkOverrides, keptOverrides])

    const links = useMemo(() => {
        if (!isRoleChange || isClusterMode) {
            const serviceLinks = memberLinksList.find((entry) => entry.member.id === serviceContainer.id)?.links
                ?? memberLinksList[0]?.links ?? []
            return serviceLinks.map(({source, destination, volumeName, isKeptAsBind}) => ({source, destination, volumeName, isKeptAsBind}))
        }
        return memberLinksList.flatMap((entry) => entry.links)
    }, [memberLinksList, isRoleChange, isClusterMode, serviceContainer.id])
    const elevatedAccess = elevatedAccessStateOf(serviceContainer, isRecreating, isElevatedAccessAllowed)
    const isElevatedAccessSent = elevatedAccess.isAllowRequired && isElevatedAccessAllowed
    const blockReason = elevatedAccess.isBlocked ? BLOCK_REASON : undefined
    const parsedPorts = useMemo(() => parsePortMappingRows(portRows), [portRows])

    const hasPublishedPorts = portRows.length > 0
    const isPortsEditable = !isClusterMode && hasPublishedPorts
    const isRowsInvalid = isPortsEditable && parsedPorts === null
    const hasUncheckedPorts = isPortsEditable && portRows.some((row, index) => {
        if (!row.isExported || row.newHost === "") return false
        const result = portValidity[index]
        return !result || result.port !== row.newHost || !result.isValid
    })

    const couchdbBareName = serviceName.trim().replace(/^couchdb_/i, "")
    const isCouchdbNameInvalid = pattern === "couchdb" &&
        (!couchdbBareName || validateInstanceName(couchdbBareName) !== undefined)
    const redisBareName = serviceName.trim().replace(/^redis_/i, "")
    const isRedisNameInvalid = pattern === "redis" &&
        (!redisBareName || validateInstanceName(redisBareName) !== undefined)
    const isCouchdbCredentialsMissing = pattern === "couchdb" &&
        ((isCouchdbUsernameRequired && !couchdbUsername.trim()) ||
            (isCouchdbPasswordRequired && !couchdbPassword))

    const currentRepo = repositoryOf(container.imageName ?? "")
    const currentTag = currentTagOf(container.imageName ?? "")
    const isImageEdited = imageDraft.trim() !== currentRepo || tagDraft.trim() !== currentTag
    const isImageInvalid = !imageDraft.trim()

    const request = useMemo(() => {
        if (isRowsInvalid || hasUncheckedPorts || elevatedAccess.isBlocked || isCouchdbNameInvalid ||
            isRedisNameInvalid || isImageInvalid || isCouchdbCredentialsMissing || links.some((link) =>
                !link.isKeptAsBind && (!link.volumeName.trim() || validateDockerName(link.volumeName.trim())))) return null

        return buildRegisterContainerRequest({
            containerId: originalRootId,
            environment,
            serviceName,
            pattern,
            pgLogin: isPgLoginRequired ? {superuser, password} : undefined,
            couchdbLogin: pattern === "couchdb" ? {username: couchdbUsername, password: couchdbPassword} : undefined,
            clickhouseLogin: pattern === "clickhouse" ? {username: clickhouseUsername, password: clickhousePassword} : undefined,
            redisPassword:
                pattern === "redis" ? redisPassword : undefined,
            registryLogin: isRegistryLoginRequired
                ? {username: registryUsername, password: registryPassword}
                : undefined,
            runner,
            links,
            isClusterMode,
            isKeepingPorts: !isPortsEditable,
            replaceRootPorts: isRoleChange && !isClusterMode,
            ports: isPortsEditable ? (parsedPorts ?? []) : [],
            imageName: isImageEdited ? imageDraft.trim() : undefined,
            imageTag: isImageEdited && tagDraft.trim() ? tagDraft.trim() : undefined,
            isElevatedAccessAllowed: isElevatedAccessSent,
            ...roleIds,
        })
    }, [originalRootId, environment, serviceName, pattern, isPgLoginRequired, superuser, password,
        isCouchdbNameInvalid, isCouchdbCredentialsMissing, couchdbUsername, couchdbPassword, clickhouseUsername, clickhousePassword,
        isRedisNameInvalid, redisPassword,
        roleIds.rootContainerId, roleIds.serviceContainerId, isRegistryLoginRequired, registryUsername,
        registryPassword, runner, links, isClusterMode, isPortsEditable, parsedPorts, isRowsInvalid, hasUncheckedPorts,
        imageDraft, tagDraft, isImageEdited, isImageInvalid, elevatedAccess.isBlocked, isElevatedAccessSent, isRoleChange])

    function handleVolumeNameChange(memberId: string, destination: string, volumeName: string) {
        const current = linkOverrides[memberId] ?? {}
        setLinkOverrides({...linkOverrides, [memberId]: {...current, [destination]: volumeName}})
    }

    function handleKeptChange(memberId: string, destination: string, isKept: boolean) {
        const current = keptOverrides[memberId] ?? {}
        setKeptOverrides({...keptOverrides, [memberId]: {...current, [destination]: isKept}})
    }

    useEffect(() => {
        onFormChange({request, isRecreating, hasPublishedPorts, blockReason})
    }, [request, isRecreating, hasPublishedPorts, blockReason])

    return (
        <div className={cls.AdoptFormContainer}>
            <div className={cls.FieldsWrapper}>
                <ImageVersionPicker
                    image={imageDraft}
                    tag={tagDraft}
                    onImageChange={setImageDraft}
                    onTagChange={setTagDraft}
                />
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
                {pattern === "clickhouse" && (
                    <ClickhouseLoginFields
                        username={clickhouseUsername}
                        password={clickhousePassword}
                        onUsernameChange={setClickhouseUsername}
                        onPasswordChange={setClickhousePassword}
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
                {pattern === "redis" && (
                    <div className={cls.NarrowField}>
                        <Input
                            label="Admin password (optional)"
                            type="password"
                            inputValue={redisPassword}
                            onChange={setRedisPassword}
                            hint="Prefilled from REDIS_PASSWORD when present; blank uses env or generates a password"
                        />
                    </div>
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
                {memberLinksList.map(({member, links: memberLinks}) => memberLinks.length > 0 && (
                    <div key={member.id ?? member.name} className={cls.MemberLinksBlock}>
                        {isRoleChange && !isClusterMode && (
                            <h4 className={cls.MemberLinksTitle}>{`Volumes — ${member.name ?? ""}`}</h4>
                        )}
                        <BindMountLinks
                            links={memberLinks}
                            onVolumeNameChange={(destination, volumeName) =>
                                handleVolumeNameChange(member.id ?? "", destination, volumeName)}
                            onKeptChange={(destination, isKept) =>
                                handleKeptChange(member.id ?? "", destination, isKept)}
                        />
                    </div>
                ))}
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
                {!hasPublishedPorts && <NoPortsNotice/>}
                <RestartNotice isClusterMode={!isRecreating}/>
            </div>
        </div>
    )
}
