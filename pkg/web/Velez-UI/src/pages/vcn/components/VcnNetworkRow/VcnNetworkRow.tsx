import {Link} from "react-router-dom"
import {Routes} from "@/app/router/Routes.ts"
import {Button, ConfirmDialog} from "@vervstack/chures"

import type {VcnNetwork} from "@/app/api/velez/verv_closed_network.pb"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import SkeletonLoader from "@/components/base/SkeletonLoader.tsx"
import {useDropVcnNetworkMutation, useVcnNetworkQuery} from "@/processes/queries/vcn.ts"
import cls from "@/pages/vcn/components/VcnNetworkRow/VcnNetworkRow.module.css"

interface Props {
    item: VcnNetwork
    onOpen: (networkId: string) => void
}

export default function VcnNetworkRow({item, onOpen}: Props) {
    const {OpenDialog, CloseDialog, LockClosing, UnlockClosing} = useDialog()
    const toaster = useToaster()
    const networkId = item.id ?? ""
    const name = item.name || networkId || "Unnamed network"
    const detailsQuery = useVcnNetworkQuery(networkId)
    const dropNetwork = useDropVcnNetworkMutation()
    const isUnavailable = !networkId || detailsQuery.isError
    const isChecking = !isUnavailable && detailsQuery.isPending

    function handleRetry() {
        detailsQuery.refetch()
    }

    function handleConfirmDrop() {
        LockClosing()
        return dropNetwork.mutateAsync(networkId)
            .then(function handleDropped() {
                UnlockClosing()
                CloseDialog()
                toaster.bake({title: "Network dropped", description: name, level: "Info"})
            })
            .catch(toaster.catchGrpc)
            .finally(UnlockClosing)
    }

    function handleDrop() {
        const message = item.source === "deployed"
            ? `Dropping ${name} deletes its Headscale data, peers, and API keys.`
            : `Dropping ${name} removes its registration from Velez.`
        OpenDialog(
            <ConfirmDialog
                danger
                title="Drop network?"
                message={message}
                confirmLabel="Drop network"
                onConfirm={handleConfirmDrop}
                onClose={CloseDialog}
            />
        )
    }

    function renderStatus() {
        if (isChecking) return <span className={cls.Status}>Checking…</span>
        if (isUnavailable) return <span className={cls.Unavailable}>Unavailable</span>
        return <span className={cls.Reachable}>Reachable</span>
    }

    function renderCount() {
        if (isChecking) return <SkeletonLoader shape="line" width="2rem"/>
        if (isUnavailable) return <span className={cls.Status}>Unknown</span>
        return detailsQuery.data?.peers?.length ?? 0
    }

    function renderName() {
        if (item.serviceName) {
            return (
                <Link
                    className={cls.NameLink}
                    to={`${Routes.Service}/${encodeURIComponent(item.serviceName)}`}
                >
                    {name}
                </Link>
            )
        }
        if (networkId) {
            return (
                <button
                    type="button"
                    className={cls.NameButton}
                    onClick={() => onOpen(networkId)}
                >
                    {name}
                </button>
            )
        }
        return name
    }

    return (
        <div className={cls.VcnNetworkRowContainer}>
            <div className={cls.Cell}>{renderName()}</div>
            <div className={`${cls.Cell} ${cls.Source}`}>{item.source || "Unknown"}</div>
            <div className={cls.Cell}>{renderStatus()}</div>
            <div className={cls.Cell}>{renderCount()}</div>
            <div className={cls.Cell}>{renderActions()}</div>
        </div>
    )

    function renderActions() {
        return (
            <div className={cls.ActionsWrapper}>
                {isUnavailable && networkId && (
                    <Button onClick={handleRetry} disabled={detailsQuery.isFetching}>Retry</Button>
                )}
                {item.source !== "deployed" && <Button
                    variant="danger"
                    onClick={handleDrop}
                    disabled={!networkId || dropNetwork.isPending}
                    aria-label={`Drop ${name}`}
                >
                    Drop
                </Button>}
            </div>
        )
    }
}
