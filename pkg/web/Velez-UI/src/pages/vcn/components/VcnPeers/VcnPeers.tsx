import {Button} from "@vervstack/chures"

import type {VcnPeer} from "@/app/api/velez/verv_closed_network.pb"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import cls from "@/pages/vcn/components/VcnPeers/VcnPeers.module.css"
import {confirmVcnAction} from "@/pages/vcn/processes/confirmVcnAction.tsx"
import {useRemoveVcnPeerMutation} from "@/processes/queries/vcn.ts"

interface Props {
    networkId: string
    peers?: VcnPeer[]
    loadError: Error | null
    onReload: () => void
}

export default function VcnPeers({networkId, peers = [], loadError, onReload}: Props) {
    const removePeer = useRemoveVcnPeerMutation(networkId)
    const error = removePeer.error ?? loadError

    function handleRetry() {
        if (removePeer.isError) removePeer.reset()
        onReload()
    }

    function renderRemoveAction(peer: VcnPeer) {
        const peerId = peer.id ?? ""
        const name = peer.host || peerId || "Unnamed peer"

        function handleRemove() {
            confirmVcnAction({
                title: "Remove peer?",
                message: `Remove ${name} from this network?`,
                confirmLabel: "Remove peer",
                onConfirm: () => removePeer.mutateAsync(peerId),
            })
        }

        return (
            <Button
                variant="danger"
                aria-label={`Remove peer ${name}`}
                disabled={!peerId || removePeer.isPending}
                onClick={handleRemove}
            >
                Remove
            </Button>
        )
    }

    function renderPeer(peer: VcnPeer) {
        return (
            <tr key={peer.id}>
                <th scope="row">{peer.host || peer.id || "Unnamed peer"}</th>
                <td className={cls.Status}>{peer.status || "Unknown"}</td>
                <td>{peer.ipAddresses?.join(", ") || "—"}</td>
                <td className={cls.Type}>{peer.type || "—"}</td>
                <td>{renderRemoveAction(peer)}</td>
            </tr>
        )
    }

    function renderTableHeading() {
        return (
            <thead>
                <tr>
                    <th scope="col">Host</th>
                    <th scope="col">Status</th>
                    <th scope="col">IP addresses</th>
                    <th scope="col">Type</th>
                    <th scope="col">Actions</th>
                </tr>
            </thead>
        )
    }

    function renderPeerTable() {
        if (peers.length === 0) return <p className={cls.EmptyMessage}>No peers have joined this network.</p>

        return (
            <table className={cls.Table} aria-label="Network peers">
                {renderTableHeading()}
                <tbody>{peers.map(renderPeer)}</tbody>
            </table>
        )
    }

    return (
        <section className={cls.VcnPeersContainer} aria-label="Peers">
            <h2 className={cls.Title}>Peers ({peers.length})</h2>
            {error && <QueryErrorState message={error.message} onRetry={handleRetry}/>}
            <div className={cls.TableWrapper}>{renderPeerTable()}</div>
        </section>
    )
}
