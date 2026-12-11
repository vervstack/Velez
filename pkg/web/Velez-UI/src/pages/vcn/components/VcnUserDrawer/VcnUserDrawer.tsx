import {Button} from "@vervstack/chures"
import cn from "classnames"

import type {Namespace, VcnPeer} from "@/app/api/velez/verv_closed_network.pb"
import StatusDot from "@/components/base/StatusDot.tsx"
import CreateKeyForm from "@/pages/vcn/components/VcnPreauthKeys/CreateKeyForm/CreateKeyForm.tsx"
import ExpireKeyForm from "@/pages/vcn/components/VcnPreauthKeys/ExpireKeyForm/ExpireKeyForm.tsx"
import VcnPreauthKeyList from "@/pages/vcn/components/VcnPreauthKeys/VcnPreauthKeyList/VcnPreauthKeyList.tsx"
import cls from "@/pages/vcn/components/VcnUserDrawer/VcnUserDrawer.module.css"

interface Props {
    networkId: string
    user?: Namespace & {nodes?: VcnPeer[]}
    view?: "nodes" | "keys"
    isOpen: boolean
    isMutating: boolean
    onClose: () => void
    onUnregister: (peer: VcnPeer) => void
}

export default function VcnUserDrawer({networkId, user, view, isOpen, isMutating, onClose, onUnregister}: Props) {
    function renderNode(peer: VcnPeer) {
        const name = peer.host || peer.id || "Unnamed node"
        const status = peer.status?.toLowerCase()
        return <div className={cls.Node} key={peer.id}>
            <strong>{name}</strong>
            <span>{peer.ipAddresses?.join(", ") || "—"}</span>
            <span className={cls.Status}><StatusDot status={status === "online" ? "online" : status === "offline" ? "offline" : "pending"}/>{peer.status || "Unknown"}</span>
            <Button type="button" variant="danger" aria-label={`Unregister ${name}`} disabled={!peer.id || isMutating} onClick={() => onUnregister(peer)}>Unregister</Button>
        </div>
    }

    return <aside className={cn(cls.VcnUserDrawerContainer, {[cls.Open]: isOpen})} aria-hidden={!isOpen}>
        <div className={cls.Inner}>
            <header className={cls.Header}>
                <h2>{view === "nodes" ? "Nodes" : "Preauth keys"} — {user?.name || user?.id}</h2>
                <Button type="button" aria-label="Close drawer" onClick={onClose}>Close</Button>
            </header>
            {view === "nodes" && user?.nodes?.map(renderNode)}
            {view === "keys" && user?.id && <div className={cls.Keys} key={`${networkId}:${user.id}`}>
                <VcnPreauthKeyList networkId={networkId} namespaceId={user.id}/>
                <CreateKeyForm networkId={networkId} namespaceId={user.id}/>
                <ExpireKeyForm networkId={networkId} namespaceId={user.id}/>
            </div>}
        </div>
    </aside>
}
