import {type FormEvent, useEffect, useMemo, useState} from "react"
import {Button, Input} from "@vervstack/chures"

import type {Namespace, VcnPeer} from "@/app/api/velez/verv_closed_network.pb"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {ApiKeysIcon} from "@/pages/service/widgets/tabIcons.tsx"
import VcnUserDrawer from "@/pages/vcn/components/VcnUserDrawer/VcnUserDrawer.tsx"
import SearchIcon from "@/assets/icons/Search.svg"
import SkeletonLoader from "@/components/base/SkeletonLoader.tsx"
import StatusDot from "@/components/base/StatusDot.tsx"
import DialogShell from "@/components/DialogShell/DialogShell.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import {confirmVcnAction} from "@/pages/vcn/processes/confirmVcnAction.tsx"
import {useCreateVcnNetworkUserMutation, useDeleteVcnNetworkUserMutation, useRemoveVcnPeerMutation, useVcnNetworkUsersQuery} from "@/processes/queries/vcn.ts"
import cls from "@/pages/vcn/components/VcnManagement.module.css"

interface Props { networkId: string }
type User = Namespace & {nodes?: VcnPeer[]}
type Row = {key: string, user?: User, isLeaving?: boolean}

function CreateUserDialog({networkId}: Props) {
    const {CloseDialog} = useDialog()
    const createUser = useCreateVcnNetworkUserMutation(networkId)
    const [name, setName] = useState("")
    const [hasNameError, setHasNameError] = useState(false)

    function handleNameChange(value: string) {
        setName(value)
        setHasNameError(false)
        createUser.reset()
    }

    function handleCreate(event: FormEvent<HTMLFormElement>) {
        event.preventDefault()
        if (createUser.isPending) return
        const trimmedName = name.trim()
        setHasNameError(!trimmedName)
        if (trimmedName) createUser.mutate(trimmedName, {onSuccess: CloseDialog})
    }

    return (
        <div className={cls.UserDialog} role="dialog" aria-modal="true" aria-label="Create user">
            <DialogShell title="Create user" onClose={CloseDialog}>
                <form className={cls.UserDialogForm} onSubmit={handleCreate}>
                    <Input label="User name" aria-label="User name" value={name} setValue={handleNameChange}
                           disabled={createUser.isPending} error={hasNameError ? "Enter a user name." : undefined}/>
                    {createUser.isError && <p role="alert">{createUser.error.message || "Failed to create user."}</p>}
                    <div className={cls.ActionsWrapper}>
                        <Button type="submit" variant="primary" disabled={createUser.isPending}>Create</Button>
                        <Button type="button" onClick={CloseDialog} disabled={createUser.isPending}>Cancel</Button>
                    </div>
                </form>
            </DialogShell>
        </div>
    )
}

function useAnimatedRows(users: User[], isLoading: boolean) {
    const desired = useMemo<Row[]>(() => isLoading
        ? [0, 1, 2].map(index => ({key: `skeleton-${index}`}))
        : users.map(user => ({key: `user-${user.id || user.name}`, user})), [users, isLoading])
    const [rows, setRows] = useState<Row[]>(desired)

    useEffect(function updateRows() {
        setRows(current => {
            const nextKeys = new Set(desired.map(row => row.key))
            return [...desired, ...current.filter(row => !nextKeys.has(row.key)).map(row => ({...row, isLeaving: true}))]
        })
        const timer = window.setTimeout(() => setRows(current => current.filter(row => !row.isLeaving)), 200)
        return () => window.clearTimeout(timer)
    }, [desired])
    return rows
}

export default function VcnUsers({networkId}: Props) {
    const users = useVcnNetworkUsersQuery(networkId)
    const deleteUser = useDeleteVcnNetworkUserMutation(networkId)
    const removePeer = useRemoveVcnPeerMutation(networkId)
    const {OpenDialog} = useDialog()
    const [search, setSearch] = useState("")
    const [drawer, setDrawer] = useState<{user: User, view: "nodes" | "keys"}>()
    const [isDrawerOpen, setIsDrawerOpen] = useState(false)
    const selectedUser = users.data?.find(user => user.id === drawer?.user.id)
    const searchText = search.toLowerCase()
    const filtered = useMemo(() => (users.data ?? []).filter(user =>
        (user.name ?? "").toLowerCase().includes(searchText) || (user.id ?? "").toLowerCase().includes(searchText)),
    [users.data, searchText])
    const rows = useAnimatedRows(filtered, users.isLoading)
    const isMutating = deleteUser.isPending || removePeer.isPending

    function handleRetry() {
        deleteUser.reset()
        removePeer.reset()
        void users.refetch()
    }

    function openCreate() { OpenDialog(<CreateUserDialog networkId={networkId}/>) }

    function handleDelete(user: User) {
        const id = user.id ?? ""
        const name = user.name || id
        confirmVcnAction({
            title: "Delete user",
            message: `Delete "${name}" from this network? This also removes the user's nodes.`,
            confirmLabel: "Delete user",
            onConfirm: () => deleteUser.mutateAsync(id),
        })
    }

    function handleUnregister(peer: VcnPeer) {
        const id = peer.id ?? ""
        const name = peer.host || id || "Unnamed node"
        confirmVcnAction({
            title: "Unregister node?",
            message: `Unregister ${name} from this network?`,
            confirmLabel: "Unregister",
            onConfirm: () => removePeer.mutateAsync(id),
        })
    }

    function renderRow(row: Row) {
        const animation = row.isLeaving ? cls.RowLeaving : cls.RowEntering
        if (!row.user) return <tbody key={row.key} className={animation}><tr aria-label="Loading user">
            {[0, 1, 2, 3, 4, 5].map(index => <td key={index}><SkeletonLoader shape="line" width="80%"/></td>)}
        </tr></tbody>
        const user = row.user
        const id = user.id ?? ""
        const name = user.name || id || "Unnamed user"
        const nodes = user.nodes?.slice(0, 3) ?? []
        const visibleNodes = nodes.length ? nodes : [undefined]
        return <tbody key={row.key} className={animation}>
            {visibleNodes.map((peer, index) => <tr key={peer?.id || index}>
                <td className={cls.Mono}>{index === 0 ? id || "—" : ""}</td>
                <th scope="row">{index === 0 ? name : ""}</th>
                <td>{peer ? peer.host || peer.id || "Unnamed node" : "—"}</td>
                <td className={cls.Mono}>{peer?.ipAddresses?.join(", ") || "—"}</td>
                <td>{peer ? <span className={cls.Status}><StatusDot status={peer.status?.toLowerCase() === "online" ? "online" : peer.status?.toLowerCase() === "offline" ? "offline" : "pending"}/>{peer.status || "Unknown"}</span> : "—"}</td>
                <td><div className={cls.ActionsWrapper}>
                    {peer && <Button type="button" variant="danger" aria-label={`Unregister ${peer.host || peer.id || "Unnamed node"}`} disabled={!peer.id || isMutating} onClick={() => handleUnregister(peer)}>Unregister</Button>}
                    {index === 0 && id && <Button type="button" aria-label={`Manage preauth keys for ${name}`} onClick={() => (setDrawer({user, view: "keys"}), setIsDrawerOpen(true))}><ApiKeysIcon/></Button>}
                    {index === 0 && id && <Button type="button" variant="danger" aria-label={`Delete user ${name}`} disabled={isMutating} onClick={() => handleDelete(user)}>Delete</Button>}
                </div></td>
            </tr>)}
            {(user.nodes?.length ?? 0) > 3 && <tr><td colSpan={6}><Button type="button" onClick={() => (setDrawer({user, view: "nodes"}), setIsDrawerOpen(true))}>{(user.nodes?.length ?? 0) - 3} more nodes</Button></td></tr>}
        </tbody>
    }

    return <section className={`${cls.SectionContainer} ${cls.Panel}`} aria-label="Users">
        <header className={`${cls.Toolbar} ${cls.UserToolbar}`}>
            <h2 className={cls.Title}>Users</h2>
            <div className={cls.UserToolbarActions}>
                <label className={cls.UserSearch}>
                    <img src={SearchIcon} alt=""/>
                    <input type="search" aria-label="Search users" placeholder="Search users" value={search}
                           onChange={event => setSearch(event.target.value)}/>
                </label>
                <Button type="button" variant="primary" aria-label="Create user" onClick={openCreate}>+</Button>
            </div>
        </header>
        <div className={cls.UserContent}>
        <div className={cls.UserMain}>
        {(deleteUser.isError || removePeer.isError) && <QueryErrorState
            message={(deleteUser.error ?? removePeer.error)?.message || "Failed to update user."} onRetry={handleRetry}/>}
        {users.isError ? <QueryErrorState message={users.error?.message || "Failed to load users."} onRetry={handleRetry}/> :
            <div className={cls.TableWrapper} aria-busy={users.isFetching}>
                <table className={cls.Table} aria-label="Headscale users">
                    <thead><tr><th scope="col">ID</th><th scope="col">Name</th><th scope="col">Node (host)</th><th scope="col">IP addresses</th><th scope="col">Status</th><th scope="col">Actions</th></tr></thead>
                    {rows.map(renderRow)}
                </table>
                {!users.isLoading && !filtered.length && <p className={cls.EmptyMessage}>{search ? "No matching users." : "No users."}</p>}
            </div>}
        </div>
        <VcnUserDrawer networkId={networkId} user={selectedUser ?? drawer?.user} view={drawer?.view} isOpen={isDrawerOpen && !!selectedUser} onClose={() => setIsDrawerOpen(false)} onUnregister={handleUnregister} isMutating={isMutating}/>
        </div>
    </section>
}
