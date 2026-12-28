import {useState} from "react"
import {useQueryClient} from "@tanstack/react-query"
import {Dropdown, Toggle} from "@vervstack/chures"
import {AnimatePresence, motion, useReducedMotion} from "framer-motion"

import cls from "@/dialogs/AutoUpdateSettingsDialog/AutoUpdateSettingsDialog.module.css"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import {AUTO_UPDATE_QUERY_KEY} from "@/processes/queries/autoUpdate.ts"
import {SelfUpgradeTrack, UpdateSettingsMutation, useGetSettingsQuery} from "@/processes/queries/settings.ts"
import type {UpdateSettingsRequest} from "@/processes/queries/settings.ts"
import Button from "@/components/base/Button.tsx"
import SkeletonLoader from "@/components/base/SkeletonLoader.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import DialogShell from "@/components/DialogShell/DialogShell.tsx"
import TrackOption from "./components/TrackOption/TrackOption.tsx"
import MajorIcon from "./components/MajorIcon/MajorIcon.tsx"
import MinorIcon from "./components/MinorIcon/MinorIcon.tsx"
import PatchIcon from "./components/PatchIcon/PatchIcon.tsx"
import RcIcon from "./components/RcIcon/RcIcon.tsx"

type AutoUpdateSettings = Pick<UpdateSettingsRequest,
    "isAutoUpdateEnabled" | "autoUpdateCheckPeriodSeconds" | "isSelfUpgradeEnabled" | "selfUpgradeTrack"
>

const TITLE = "Auto-update settings"
const CHECK_PERIOD_OPTIONS = [
    {id: "30", name: "30s"},
    {id: "60", name: "1m"},
    {id: "300", name: "5m"},
    {id: "900", name: "15m"},
    {id: "1800", name: "30m"},
    {id: "3600", name: "1h"},
    {id: "21600", name: "6h"},
    {id: "86400", name: "24h"},
]
const TRACK_OPTIONS = [
    {value: SelfUpgradeTrack.SELF_UPGRADE_TRACK_MAJOR, version: "vX.0.0", caption: "every major version", icon: <MajorIcon/>},
    {value: SelfUpgradeTrack.SELF_UPGRADE_TRACK_MINOR, version: "vX.Y.0", caption: "every minor version", icon: <MinorIcon/>},
    {value: SelfUpgradeTrack.SELF_UPGRADE_TRACK_PATCH, version: "vX.Y.Z", caption: "every patch", icon: <PatchIcon/>},
    {value: SelfUpgradeTrack.SELF_UPGRADE_TRACK_RC, version: "RC", caption: "every release candidate", icon: <RcIcon/>},
]

function renderAutoUpdateSection(
    isAutoUpdateEnabled: boolean,
    isPending: boolean,
    periodOptions: typeof CHECK_PERIOD_OPTIONS,
    checkPeriod: string,
    handleAutoUpdateChange: (isChecked: boolean) => void,
    handlePeriodChange: (value: string[]) => void,
) {
    return (
        <section className={cls.Section}>
            <h3 className={cls.SectionTitle}>Auto-update worker</h3>
            <Toggle
                label="Enable auto-update worker"
                checked={isAutoUpdateEnabled}
                onChange={handleAutoUpdateChange}
                disabled={isPending}
            />
            <Dropdown
                label="Check period"
                options={periodOptions}
                value={[checkPeriod]}
                onChange={handlePeriodChange}
                portal
            />
        </section>
    )
}

function renderSelfUpgradeSection(
    isSelfUpgradeEnabled: boolean,
    isPending: boolean,
    track: SelfUpgradeTrack,
    reduceMotion: boolean,
    handleSelfUpgradeChange: (isChecked: boolean) => void,
    handleTrackChange: (value: SelfUpgradeTrack) => void,
) {
    return (
        <section className={cls.Section}>
            <h3 className={cls.SectionTitle}>Self-upgrade</h3>
            <Toggle
                label="Enable self-upgrade"
                checked={isSelfUpgradeEnabled}
                onChange={handleSelfUpgradeChange}
                disabled={isPending}
            />
            <AnimatePresence initial={false}>
                {isSelfUpgradeEnabled && (
                    <motion.div
                        className={cls.TrackReveal}
                        initial={{opacity: 0, height: 0}}
                        animate={{opacity: 1, height: "auto"}}
                        exit={{opacity: 0, height: 0}}
                        transition={{duration: reduceMotion ? 0 : 0.2, ease: "easeOut"}}
                    >
                        <div className={cls.TrackOptions} role="radiogroup" aria-label="Self-upgrade track">
                            {TRACK_OPTIONS.map((option) => (
                                <TrackOption key={option.value} track={option.value} version={option.version}
                                    caption={option.caption} icon={option.icon} selected={track === option.value}
                                    disabled={isPending || !isSelfUpgradeEnabled} onChange={handleTrackChange}/>
                            ))}
                        </div>
                    </motion.div>
                )}
            </AnimatePresence>
        </section>
    )
}

export default function AutoUpdateSettingsDialog() {
    const {CloseDialog, LockClosing, UnlockClosing} = useDialog()
    const toaster = useToaster()
    const queryClient = useQueryClient()
    const settingsQuery = useGetSettingsQuery()
    const updateSettings = UpdateSettingsMutation()
    const reduceMotion = Boolean(useReducedMotion())
    const [draft, setDraft] = useState<AutoUpdateSettings>({})

    const settings = settingsQuery.data?.settings
    const savedIsAutoUpdateEnabled = settings?.isAutoUpdateEnabled ?? false
    const savedCheckPeriod = String(settings?.autoUpdateCheckPeriodSeconds ?? 0)
    const savedIsSelfUpgradeEnabled = settings?.isSelfUpgradeEnabled ?? false
    const savedTrack = settings?.selfUpgradeTrack ?? SelfUpgradeTrack.SELF_UPGRADE_TRACK_PATCH
    const isAutoUpdateEnabled = draft.isAutoUpdateEnabled ?? savedIsAutoUpdateEnabled
    const checkPeriod = draft.autoUpdateCheckPeriodSeconds ?? savedCheckPeriod
    const isSelfUpgradeEnabled = draft.isSelfUpgradeEnabled ?? savedIsSelfUpgradeEnabled
    const track = draft.selfUpgradeTrack ?? savedTrack
    const isPending = updateSettings.isPending

    const periodOptions = CHECK_PERIOD_OPTIONS.some((option) => option.id === savedCheckPeriod)
        ? CHECK_PERIOD_OPTIONS
        : [...CHECK_PERIOD_OPTIONS, {id: savedCheckPeriod, name: `${savedCheckPeriod}s`}]

    const request: UpdateSettingsRequest = {}
    if (isAutoUpdateEnabled !== savedIsAutoUpdateEnabled) request.isAutoUpdateEnabled = isAutoUpdateEnabled
    if (checkPeriod !== savedCheckPeriod) request.autoUpdateCheckPeriodSeconds = checkPeriod
    if (isSelfUpgradeEnabled !== savedIsSelfUpgradeEnabled) request.isSelfUpgradeEnabled = isSelfUpgradeEnabled
    if (track !== savedTrack) request.selfUpgradeTrack = track
    const canSave = settingsQuery.isSuccess && !isPending && Object.keys(request).length > 0

    function handleAutoUpdateChange(isChecked: boolean) {
        setDraft((current) => ({...current, isAutoUpdateEnabled: isChecked}))
    }

    function handlePeriodChange(value: string[]) {
        setDraft((current) => ({...current, autoUpdateCheckPeriodSeconds: value[0]}))
    }

    function handleSelfUpgradeChange(isChecked: boolean) {
        setDraft((current) => ({...current, isSelfUpgradeEnabled: isChecked}))
    }

    function handleTrackChange(track: SelfUpgradeTrack) {
        setDraft((current) => ({...current, selfUpgradeTrack: track}))
    }

    function handleRetry() {
        settingsQuery.refetch()
    }

    function handleSave() {
        if (!canSave) return

        LockClosing()
        updateSettings.mutateAsync(request)
            .finally(UnlockClosing)
            .then(function handleSaved() {
                queryClient.invalidateQueries({queryKey: AUTO_UPDATE_QUERY_KEY})
                CloseDialog()
            })
            .catch(toaster.catchGrpc)
    }

    function renderContent() {
        if (settingsQuery.isLoading) return <SkeletonLoader shape="block" height="5rem"/>
        if (settingsQuery.isError) {
            return <QueryErrorState message="Failed to load settings." onRetry={handleRetry}/>
        }

        return (
            <fieldset className={cls.FieldsWrapper} disabled={isPending}>
                {renderAutoUpdateSection(
                    isAutoUpdateEnabled, isPending, periodOptions, checkPeriod,
                    handleAutoUpdateChange, handlePeriodChange,
                )}
                {renderSelfUpgradeSection(
                    isSelfUpgradeEnabled, isPending, track, reduceMotion,
                    handleSelfUpgradeChange, handleTrackChange,
                )}
            </fieldset>
        )
    }

    return (
        <div className={cls.AutoUpdateSettingsDialogContainer} role="dialog" aria-modal="true" aria-label={TITLE}>
            <DialogShell title={TITLE} onClose={isPending ? undefined : CloseDialog}>
                {renderContent()}
                <div className={cls.ActionsRow}>
                    <Button variant="secondary" onClick={CloseDialog} disabled={isPending}>Cancel</Button>
                    <Button variant="primary" onClick={handleSave} disabled={!canSave}>
                        {isPending ? "Saving…" : "Save"}
                    </Button>
                </div>
            </DialogShell>
        </div>
    )
}
