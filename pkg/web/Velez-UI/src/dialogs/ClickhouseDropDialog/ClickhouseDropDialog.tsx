import cls from "@/dialogs/ClickhouseDropDialog/ClickhouseDropDialog.module.css"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import {DropClickhouseInstanceMutation} from "@/processes/queries/clickhouse.ts"
import Button from "@/components/base/Button.tsx"
import DialogShell from "@/components/DialogShell/DialogShell.tsx"

interface Props {
    name: string
    onDropped?(): void
}

export default function ClickhouseDropDialog({name, onDropped}: Props) {
    const {CloseDialog} = useDialog()
    const toaster = useToaster()
    const dropInstance = DropClickhouseInstanceMutation()

    function handleConfirm() {
        dropInstance.mutateAsync(name)
            .then(() => {
                CloseDialog()
                onDropped?.()
            })
            .catch(toaster.catchGrpc)
    }

    return (
        <div className={cls.ClickhouseDropDialogContainer}>
            <DialogShell title="Drop ClickHouse node" onClose={CloseDialog}>
                <div className={cls.Content}>
                    <p className={cls.ConfirmText}>
                        Drop <strong>{name}</strong>? Its container and dedicated data volume are permanently deleted.
                    </p>
                    <p className={cls.ConfirmText}>
                        Dropping a replica leaves the master and other replicas&apos; data intact. Dropping a Keeper voter can
                        change Keeper quorum — drop replicas from last-added first.
                    </p>
                    <div className={cls.ActionsRow}>
                        <Button variant="secondary" onClick={CloseDialog} disabled={dropInstance.isPending}>Cancel</Button>
                        <Button variant="danger" onClick={handleConfirm} disabled={dropInstance.isPending}>
                            {dropInstance.isPending ? "Dropping…" : "Drop"}
                        </Button>
                    </div>
                </div>
            </DialogShell>
        </div>
    )
}
