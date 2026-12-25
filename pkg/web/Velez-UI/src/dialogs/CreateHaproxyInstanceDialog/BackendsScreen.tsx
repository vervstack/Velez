import type {StepScreenProps} from "@/dialogs/StepsDialog/Step.ts"
import type {HaproxyWizardContext} from "@/dialogs/CreateHaproxyInstanceDialog/haproxyWizardContext.ts"
import {isCouchdbEngine} from "@/dialogs/CreateHaproxyInstanceDialog/haproxyWizardContext.ts"
import PostgresScreen from "@/dialogs/CreateHaproxyInstanceDialog/PostgresScreen/PostgresScreen.tsx"
import CouchdbScreen from "@/dialogs/CreateHaproxyInstanceDialog/CouchdbScreen/CouchdbScreen.tsx"

export default function BackendsScreen(props: StepScreenProps<HaproxyWizardContext>) {
    if (isCouchdbEngine(props.engine)) return <CouchdbScreen {...props}/>

    return <PostgresScreen {...props}/>
}
