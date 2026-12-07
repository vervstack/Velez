import ProbeFields from "@/dialogs/CreateServiceDialog/components/ProbeFields/ProbeFields.tsx"
import type {WebServerOnboardContext} from "@/dialogs/CreateServiceDialog/processes/webServerOnboardContext.ts"
import cls from "@/dialogs/CreateServiceDialog/screens/WebServerOnboardSteps/WebServerOnboardSteps.module.css"
import type {StepScreenProps} from "@/dialogs/StepsDialog/Step.ts"

export default function WebServerProbesStep({liveness, readiness, updateContext}: StepScreenProps<WebServerOnboardContext>) {
    return (
        <div className={cls.StepContainer}>
            <div className={cls.Probes}>
                <ProbeFields title="Liveness" value={liveness} onChange={(liveness) => updateContext({liveness})}/>
                <ProbeFields title="Readiness" value={readiness} onChange={(readiness) => updateContext({readiness})}/>
            </div>
            <p className={cls.Note}>Probes are optional. Turn on a probe to configure it.</p>
        </div>
    )
}
