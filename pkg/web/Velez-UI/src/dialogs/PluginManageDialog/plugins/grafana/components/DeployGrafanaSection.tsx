import {useState} from "react"
import {Checkbox} from "@vervstack/chures"

import cls from "@/dialogs/PluginManageDialog/plugins/grafana/GrafanaPluginForm.module.css"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import {validateInstanceName} from "@/processes/mappings/instanceName.ts"
import type {CreateGrafanaInstanceRequest} from "@/processes/api/observability.ts"
import Button from "@/components/base/Button.tsx"
import Input from "@/components/base/Input.tsx"

interface Props {
    onDeploy: (req: CreateGrafanaInstanceRequest) => void
}

export default function DeployGrafanaSection({onDeploy}: Props) {
    const [deployName, setDeployName] = useState("grafana")
    const [nameError, setNameError] = useState<string | undefined>(undefined)
    const [includeLoki, setIncludeLoki] = useState(true)
    const [includeVM, setIncludeVM] = useState(true)
    const [includeTempo, setIncludeTempo] = useState(true)
    const [includeAlloy, setIncludeAlloy] = useState(true)
    const toaster = useToaster()

    function handleNameChange(value: string) {
        setDeployName(value)
        if (nameError) setNameError(value.trim() ? validateInstanceName(value) : "Name is required")
    }

    function handleDeploy() {
        const trimmed = deployName.trim()
        const error = trimmed ? validateInstanceName(trimmed) : "Name is required"
        if (error) {
            setNameError(error)
            toaster.bake({title: "Invalid stack name", description: error, level: "Warn"})
            return
        }
        setNameError(undefined)
        onDeploy({
            name: trimmed,
            includeLoki,
            includeVictoriaMetrics: includeVM,
            includeTempo,
            includeAlloy,
        })
    }

    return (
        <section className={cls.Section}>
            <div className={cls.SectionHeader}>
                <h3 className={cls.SectionTitle}>Deploy Grafana stack</h3>
            </div>
            <p className={cls.HintText}>
                Deploys Grafana and selected backends as Velez services and links them here (uses the same Grafana
                AAS deployment). Provisions datasources and starter dashboards automatically.
            </p>
            <div className={cls.DeployBox}>
                <Input
                    label="Name"
                    inputValue={deployName}
                    onChange={handleNameChange}
                    placeholder="grafana"
                    error={nameError}
                />
                <div className={cls.CheckboxGrid}>
                    <Checkbox label="Loki" checked={includeLoki} onChange={setIncludeLoki}/>
                    <Checkbox label="VictoriaMetrics" checked={includeVM} onChange={setIncludeVM}/>
                    <Checkbox label="Tempo" checked={includeTempo} onChange={setIncludeTempo}/>
                    <Checkbox label="Alloy collector" checked={includeAlloy} onChange={setIncludeAlloy}/>
                </div>
                <div className={cls.ActionsRow}>
                    <Button variant="primary" onClick={handleDeploy}>Deploy stack</Button>
                </div>
            </div>
        </section>
    )
}
