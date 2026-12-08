import {Dropdown, parseGrpcError} from "@vervstack/chures"

import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import Input from "@/components/base/Input.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import type {WebServerOnboardContext} from "@/dialogs/CreateServiceDialog/processes/webServerOnboardContext.ts"
import cls from "@/dialogs/CreateServiceDialog/screens/WebServerOnboardSteps/WebServerOnboardSteps.module.css"
import type {StepScreenProps} from "@/dialogs/StepsDialog/Step.ts"
import {validateWebServerName} from "@/processes/mappings/instanceName.ts"
import {ListEnvironmentsQuery} from "@/processes/queries/control_plane.ts"

export default function WebServerDetailsStep({selection, containerNameDraft, nameDraft, environmentDraft, updateContext}: StepScreenProps<WebServerOnboardContext>) {
    const toaster = useToaster()
    const environments = ListEnvironmentsQuery(!selection)
    const options = (environments.data?.environments ?? []).map((env) => ({
        id: env.name ?? "",
        name: env.name ?? "",
    }))

    const containerName = selection?.containerName ?? containerNameDraft.trim()
    const environment = selection?.environment ?? environmentDraft
    const nameError = validateWebServerName(nameDraft.trim() || containerName)

    return (
        <div className={cls.StepContainer}>
            {selection
                ? <p className={cls.Intro}>Docker container <strong>{containerName}</strong> · Environment {environment || "Default"}</p>
                : <Input
                    label="Docker container name"
                    inputValue={containerNameDraft}
                    onChange={(nextName) => updateContext({containerNameDraft: nextName,
                        nameDraft: nameDraft === containerNameDraft ? nextName : nameDraft})}
                />
            }
            <Input
                label="Service name (optional)"
                inputValue={nameDraft}
                onChange={(nameDraft) => updateContext({nameDraft})}
                error={nameError}
            />
            {!selection && (environments.isError ? (
                <QueryErrorState message="Failed to load environments." onRetry={() => void environments.refetch()}/>
            ) : (
                <Dropdown
                    label="Environment"
                    placeholder="Default"
                    options={options}
                    value={environmentDraft ? [environmentDraft] : []}
                    onChange={(ids) => updateContext({environmentDraft: ids[0] ?? ""})}
                    isLoading={environments.isLoading}
                    onError={(err) => toaster.catchGrpc(parseGrpcError(err))}
                    portal
                />
            ))}
            <p className={cls.Note}>On a single node, nginx and containers sharing its network namespace restart when
                adoption is applied. In cluster mode, Velez binds the running container immediately.</p>
        </div>
    )
}
