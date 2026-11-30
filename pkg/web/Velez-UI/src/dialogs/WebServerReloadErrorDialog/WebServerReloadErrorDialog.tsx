import cls from "@/dialogs/WebServerReloadErrorDialog/WebServerReloadErrorDialog.module.css"
import Button from "@/components/base/Button.tsx"
import DialogShell from "@/components/DialogShell/DialogShell.tsx"

interface Props {
    serviceName: string
    output: string
    onClose(): void
}

export default function WebServerReloadErrorDialog({serviceName, output, onClose}: Props) {
    return (
        <DialogShell title="Reload failed" onClose={onClose}>
            <p className={cls.Description}>
                nginx rejected the configuration of {serviceName}. The previous configuration is still active.
            </p>
            <pre className={cls.Output}>{output}</pre>
            <Button variant="secondary" onClick={onClose}>Close</Button>
        </DialogShell>
    )
}
