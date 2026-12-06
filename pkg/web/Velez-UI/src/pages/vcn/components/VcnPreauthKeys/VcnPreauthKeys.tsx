import {useMemo, useState} from "react"
import {Dropdown} from "@vervstack/chures"

import SkeletonLoader from "@/components/base/SkeletonLoader.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import cls from "@/pages/vcn/components/VcnManagement.module.css"
import CreateKeyForm from "@/pages/vcn/components/VcnPreauthKeys/CreateKeyForm/CreateKeyForm.tsx"
import ExpireKeyForm from "@/pages/vcn/components/VcnPreauthKeys/ExpireKeyForm/ExpireKeyForm.tsx"
import VcnPreauthKeyList from "@/pages/vcn/components/VcnPreauthKeys/VcnPreauthKeyList/VcnPreauthKeyList.tsx"
import {useVcnNetworkUsersQuery} from "@/processes/queries/vcn.ts"

interface Props {
    networkId: string
}

export default function VcnPreauthKeys({networkId}: Props) {
    const users = useVcnNetworkUsersQuery(networkId)
    const [selection, setSelection] = useState<{networkId: string, userId: string}>()
    const options = useMemo(() => users.data?.flatMap(({id, name}) => id ? [{id, name: name || id}] : []) ?? [],
        [users.data])
    const selectedUser = selection?.networkId === networkId
        ? options.find(({id}) => id === selection.userId)
        : undefined

    function handleUserChange([userId]: string[]) {
        setSelection(userId ? {networkId, userId} : undefined)
    }

    function renderUserSelector() {
        if (users.isLoading) return <SkeletonLoader shape="line" width="16rem"/>
        if (users.isError) {
            return (
                <QueryErrorState
                    message={users.error?.message || "Failed to load users."}
                    onRetry={users.refetch}
                />
            )
        }
        if (!options.length) return <p className={cls.EmptyMessage}>Create a user to manage preauth keys.</p>

        return (
            <Dropdown
                placeholder="Select a user"
                options={options}
                value={selectedUser ? [selectedUser.id] : []}
                onChange={handleUserChange}
                portal
            />
        )
    }

    function renderSelectedUser() {
        if (!selectedUser || users.isError) return null

        const {id: namespaceId} = selectedUser
        return (
            <div className={cls.SectionContainer} key={`${networkId}:${namespaceId}`}>
                <VcnPreauthKeyList networkId={networkId} namespaceId={namespaceId}/>
                <CreateKeyForm networkId={networkId} namespaceId={namespaceId}/>
                <ExpireKeyForm networkId={networkId} namespaceId={namespaceId}/>
            </div>
        )
    }

    return (
        <section className={`${cls.SectionContainer} ${cls.Panel}`} aria-label="Preauth keys">
            <h2 className={cls.Title}>Preauth keys</h2>
            {renderUserSelector()}
            {renderSelectedUser()}
        </section>
    )
}
