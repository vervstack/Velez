import {ConfirmDialog} from "@vervstack/chures"

import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"

interface Confirmation {
    title: string
    message: string
    confirmLabel: string
    onConfirm: () => Promise<unknown>
}

export function confirmVcnAction({title, message, confirmLabel, onConfirm}: Confirmation) {
    const {OpenDialog, CloseDialog, LockClosing, UnlockClosing} = useDialog.getState()

    function handleConfirm() {
        LockClosing()
        return onConfirm().then(closeConfirmation, closeConfirmation)
    }

    function closeConfirmation() {
        UnlockClosing()
        CloseDialog()
    }

    OpenDialog(
        <ConfirmDialog
            danger
            title={title}
            message={message}
            confirmLabel={confirmLabel}
            onConfirm={handleConfirm}
            onClose={CloseDialog}
        />,
    )
}
