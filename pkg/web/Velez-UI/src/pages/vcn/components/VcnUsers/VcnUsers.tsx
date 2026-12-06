import {useState} from "react"
import type {FormEvent} from "react"
import {Button, Input} from "@vervstack/chures"

import type {Namespace} from "@/app/api/velez/verv_closed_network.pb"
import SkeletonLoader from "@/components/base/SkeletonLoader.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import {confirmVcnAction} from "@/pages/vcn/processes/confirmVcnAction.tsx"
import {
    useCreateVcnNetworkUserMutation,
    useDeleteVcnNetworkUserMutation,
    useVcnNetworkUsersQuery,
} from "@/processes/queries/vcn.ts"
import cls from "@/pages/vcn/components/VcnManagement.module.css"

interface Props {
    networkId: string
}

function renderTableHeading() {
    return (
        <thead>
            <tr>
                <th scope="col">ID</th>
                <th scope="col">Name</th>
                <th scope="col">Actions</th>
            </tr>
        </thead>
    )
}

export default function VcnUsers({networkId}: Props) {
    const users = useVcnNetworkUsersQuery(networkId)
    const createUser = useCreateVcnNetworkUserMutation(networkId)
    const deleteUser = useDeleteVcnNetworkUserMutation(networkId)
    const [name, setName] = useState("")
    const [hasNameError, setHasNameError] = useState(false)
    const isMutating = createUser.isPending || deleteUser.isPending

    function handleNameChange(value: string) {
        setName(value)
        setHasNameError(false)
        createUser.reset()
    }

    function handleCreate(event: FormEvent<HTMLFormElement>) {
        event.preventDefault()
        if (isMutating) return
        const trimmedName = name.trim()
        setHasNameError(!trimmedName)
        if (!trimmedName) return
        deleteUser.reset()
        createUser.mutate(trimmedName, {onSuccess: handleCreated})
    }

    function handleCreated() {
        setName("")
    }

    function handleRetry() {
        createUser.reset()
        deleteUser.reset()
        void users.refetch()
    }

    function renderDeleteButton(id: string, name: string) {
        function confirmDelete() {
            createUser.reset()
            return deleteUser.mutateAsync(id)
        }

        function handleDelete() {
            confirmVcnAction({
                title: "Delete user",
                message: `Delete "${name}" from this network? This also removes the user's nodes.`,
                confirmLabel: "Delete user",
                onConfirm: confirmDelete,
            })
        }

        return (
            <Button type="button" variant="danger" aria-label={`Delete user ${name}`}
                    onClick={handleDelete} disabled={isMutating}>
                Delete
            </Button>
        )
    }

    function renderUser({id, name}: Namespace) {
        return (
            <tr key={id || name}>
                <td className={cls.Mono}>{id || "—"}</td>
                <th scope="row">{name || "—"}</th>
                <td>{id && renderDeleteButton(id, name || id)}</td>
            </tr>
        )
    }

    function renderUsers() {
        if (users.isLoading) return <SkeletonLoader shape="line" width="100%"/>
        if (users.isError) {
            return <QueryErrorState message={users.error?.message || "Failed to load users."} onRetry={handleRetry}/>
        }
        if (!users.data?.length) return <p className={cls.EmptyMessage}>No users.</p>

        return (
            <table className={cls.Table} aria-label="Headscale users">
                {renderTableHeading()}
                <tbody>{users.data.map(renderUser)}</tbody>
            </table>
        )
    }

    function renderMutationError() {
        if (deleteUser.isError) {
            const message = deleteUser.error.message || "Failed to delete user."
            return <QueryErrorState message={message} onRetry={handleRetry}/>
        }
        if (createUser.isError) {
            const message = createUser.error.message || "Failed to create user."
            return <QueryErrorState message={message} onRetry={handleRetry}/>
        }
        return null
    }

    return (
        <section className={`${cls.SectionContainer} ${cls.Panel}`} aria-label="Users">
            <header className={cls.Toolbar}>
                <h2 className={cls.Title}>Users</h2>
                {users.isSuccess && (
                <form className={cls.FormWrapper} onSubmit={handleCreate}>
                    <Input label="User name" aria-label="User name" value={name} setValue={handleNameChange}
                           disabled={isMutating} error={hasNameError ? "Enter a user name." : undefined}/>
                    <Button type="submit" variant="primary" disabled={isMutating}>
                        {createUser.isPending ? "Creating…" : "Create user"}
                    </Button>
                </form>
                )}
            </header>
            <div className={cls.TableWrapper} aria-busy={users.isFetching}>{renderUsers()}</div>
            {renderMutationError()}
        </section>
    )
}
