import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import DialogShell from "@/components/DialogShell/DialogShell.tsx"
import WebServerOnboardScreen, {
    type WebServerOnboardSelection,
} from "@/dialogs/CreateServiceDialog/screens/WebServerOnboardScreen/WebServerOnboardScreen.tsx"

export function openWebServerOnboardDialog(selection?: WebServerOnboardSelection) {
    useDialog.getState().OpenDialog(
        <DialogShell title="Onboard WebServer">
            <WebServerOnboardScreen selection={selection}/>
        </DialogShell>,
    )
}
