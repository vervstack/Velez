import CreateServiceDialog from "@/dialogs/CreateServiceDialog/CreateServiceDialog.tsx"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import Button from "@/components/base/Button.tsx"

export default function VictoriaMetricsPage() {
    const {OpenDialog} = useDialog()
    return <div><Button onClick={() => OpenDialog(<CreateServiceDialog initialScreen="victoriaMetrics"/>)}>Create VictoriaMetrics</Button></div>
}
