import ProbeFields from "@/dialogs/CreateServiceDialog/components/ProbeFields/ProbeFields.tsx"
import type {WebServerOnboardContext} from "@/dialogs/CreateServiceDialog/processes/webServerOnboardContext.ts"
import cls from "@/dialogs/CreateServiceDialog/screens/WebServerOnboardSteps/WebServerOnboardSteps.module.css"
import type {StepScreenProps} from "@/dialogs/StepsDialog/Step.ts"

export default function WebServerProbesStep({liveness, readiness, updateContext}: StepScreenProps<WebServerOnboardContext>) {
    return (
        <div className={cls.StepContainer}>
            <details className={cls.Probes} open>
                <summary>Health probes</summary>
                <ProbeFields title="Liveness" value={liveness} onChange={(liveness) => updateContext({liveness})}/>
                <ProbeFields title="Readiness" value={readiness} onChange={(readiness) => updateContext({readiness})}/>
            </details>
            <p className={cls.Note}>Probes are optional. Leave the type as None to skip a probe.</p>
        </div>
    )
}
