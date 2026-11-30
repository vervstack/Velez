import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import DialogShell from "@/components/DialogShell/DialogShell.tsx"
import WebServerOnboardScreen from "@/dialogs/CreateServiceDialog/screens/WebServerOnboardScreen/WebServerOnboardScreen.tsx"

export function openWebServerOnboardDialog() {
    useDialog.getState().OpenDialog(
        <DialogShell title="Onboard WebServer">
            <WebServerOnboardScreen/>
        </DialogShell>,
    )
}
