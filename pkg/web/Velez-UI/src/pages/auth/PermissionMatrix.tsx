import {useMemo, useState} from "react"
import {Checkbox, SegmentedControl} from "@vervstack/chures"

import {type AuthRpcGroup, AuthRpcKind} from "@/processes/api/auth.ts"
import Button from "@/components/base/Button.tsx"
import Input from "@/components/base/Input.tsx"
import SkeletonLoader from "@/components/base/SkeletonLoader.tsx"
import {type RpcFilter, filterGroups, kindShortLabel, selectedInList, setMethodsSelected} from "@/pages/auth/permissions.ts"
import cls from "@/pages/auth/AuthPage.module.css"

const FILTER_OPTIONS = [
    {value: "all", content: "All"},
    {value: "readonly", content: "Read-only"},
    {value: "read-write", content: "Read-write"},
    {value: "delete", content: "Delete"},
]

interface MethodViewProps {
    method: NonNullable<AuthRpcGroup["methods"]>[number]
    selected: boolean
    onToggle: (fullMethod: string, checked: boolean) => void
}

function MethodView({method, selected, onToggle}: MethodViewProps) {
    const fullMethod = method.fullMethod || method.name || ""
    const kind = method.kind || AuthRpcKind.AUTH_RPC_KIND_UNSPECIFIED

    return <div className={cls.MethodRow}>
        <Checkbox checked={selected} label={method.name || fullMethod}
            onChange={(checked) => onToggle(fullMethod, checked)}/>
        <span className={cls.KindBadge} data-kind={kind}>{kindShortLabel(method.kind)}</span>
    </div>
}

interface GroupCardViewProps {
    group: AuthRpcGroup
    fullGroup: AuthRpcGroup | undefined
    selectedSet: Set<string>
    onToggleGroup: (groupKey: string, checked: boolean) => void
    onToggleMethod: (fullMethod: string, checked: boolean) => void
}

function GroupCardView({group, fullGroup, selectedSet, onToggleGroup, onToggleMethod}: GroupCardViewProps) {
    const groupKey = group.fullName || group.name || ""
    const fullMethods = (fullGroup?.methods || []).map(m => m.fullMethod || m.name || "").filter(Boolean)
    const fullSelected = selectedInList(fullMethods, selectedSet)
    const allChecked = fullMethods.length > 0 && fullSelected === fullMethods.length

    return <section className={cls.GroupCard}>
        <div className={cls.GroupHeader}>
            <Checkbox checked={allChecked} label={`${group.name || groupKey} (${fullSelected}/${fullMethods.length})`}
                onChange={(checked) => onToggleGroup(groupKey, checked)}/>
        </div>
        <div className={cls.MethodGrid}>
            {(group.methods || []).map(method => (
                <MethodView key={method.fullMethod || method.name} method={method}
                    selected={selectedSet.has(method.fullMethod || method.name || "")} onToggle={onToggleMethod}/>
            ))}
        </div>
    </section>
}

interface PermissionMatrixProps {
    groups: AuthRpcGroup[]
    isLoading: boolean
    isError: boolean
    selected: string[]
    onChangeSelected: (update: (current: string[]) => string[]) => void
}

export default function PermissionMatrix({groups, isLoading, isError, selected, onChangeSelected}: PermissionMatrixProps) {
    const [filter, setFilter] = useState<RpcFilter>("all")
    const [search, setSearch] = useState("")

    const groupsByKey = useMemo(() => {
        const map = new Map<string, AuthRpcGroup>()
        for (const group of groups) map.set(group.fullName || group.name || "", group)
        return map
    }, [groups])

    const filtered = useMemo(() => filterGroups(groups, filter, search), [groups, filter, search])
    const selectedSet = useMemo(() => new Set(selected), [selected])
    const matchingMethods = useMemo(
        () => filtered.flatMap(group => (group.methods || []).map(m => m.fullMethod || m.name || "")).filter(Boolean),
        [filtered],
    )

    function handleSelectGroup(groupKey: string, checked: boolean) {
        const fullGroup = groupsByKey.get(groupKey)
        const targets = (fullGroup?.methods || []).map(m => m.fullMethod || m.name || "").filter(Boolean)
        onChangeSelected(current => setMethodsSelected(current, targets, checked))
    }

    function handleToggleMethod(fullMethod: string, checked: boolean) {
        onChangeSelected(current => setMethodsSelected(current, [fullMethod], checked))
    }

    return <div className={cls.MatrixWrapper}>
        <div className={cls.FilterSection}>
            <SegmentedControl options={FILTER_OPTIONS} value={filter} onChange={(v) => setFilter(v as RpcFilter)}/>
            <Input placeholder="Filter RPC or group name…" inputValue={search} onChange={setSearch}/>
        </div>

        <div className={cls.BulkBar}>
            <span className={cls.Counter}>{selected.length} RPCs selected</span>
            <div className={cls.ButtonRow}>
                <Button variant="secondary" size="action" disabled={matchingMethods.length === 0}
                    onClick={() => onChangeSelected(current => setMethodsSelected(current, matchingMethods, true))}>
                    Select matching ({matchingMethods.length})
                </Button>
                <Button variant="ghost" size="action" disabled={matchingMethods.length === 0}
                    onClick={() => onChangeSelected(current => setMethodsSelected(current, matchingMethods, false))}>
                    Clear matching
                </Button>
            </div>
        </div>

        {isLoading && <SkeletonLoader shape="block" width="100%" height="12rem"/>}
        {isError && <p role="alert" className={cls.ErrorText}>Failed to load RPC catalog.</p>}
        {!isLoading && !isError && (
            <div className={cls.GroupsScroll}>
                {filtered.map(group => (
                    <GroupCardView key={group.fullName || group.name} group={group}
                        fullGroup={groupsByKey.get(group.fullName || group.name || "")}
                        selectedSet={selectedSet} onToggleGroup={handleSelectGroup} onToggleMethod={handleToggleMethod}/>
                ))}
                {filtered.length === 0 && <p className={cls.EmptyHint}>No RPCs match the current filter.</p>}
            </div>
        )}
    </div>
}
