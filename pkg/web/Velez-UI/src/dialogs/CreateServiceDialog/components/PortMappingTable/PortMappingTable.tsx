import cn from "classnames"
import {Checkbox} from "@vervstack/chures"

import PortPairInput from "@/components/complex/PortMappingsEditor/PortPairInput.tsx"
import cls from "@/dialogs/CreateServiceDialog/components/PortMappingTable/PortMappingTable.module.css"
import {PortMappingRow} from "@/dialogs/CreateServiceDialog/processes/portMapping.ts"

const VOLUMES_TEXT = "Container has volumes: it is stopped (kept, not deleted) before the new one starts."
const INVALID_TEXT = "Each exported host port must be 1–65535, with no duplicates."

interface Props {
    rows: PortMappingRow[]
    hasVolumes: boolean
    isInvalid: boolean
    onRowsChange(rows: PortMappingRow[]): void
    onPortValidityChange(index: number, port: string, isValid: boolean): void
}

export default function PortMappingTable({rows, hasVolumes, isInvalid, onRowsChange, onPortValidityChange}: Props) {
    function renderCells(row: PortMappingRow, index: number) {
        function handleNewHostChange(port: number | null) {
            const newHost = port === null ? "" : String(port)
            onRowsChange(rows.map((current, i) => (i === index ? {...current, newHost} : current)))
        }

        function handleExportedChange(isExported: boolean) {
            onRowsChange(rows.map((current, i) => (i === index ? {...current, isExported} : current)))
        }

        const key = `${row.containerPort}/${row.protocol}`
        return [
            <span key={key + ":container"} className={cls.Cell}>{row.containerPort}</span>,
            <span key={key + ":now"} className={cls.Cell}>{row.currentHost}</span>,
            <div key={key + ":export"} className={cls.CheckCell}>
                <Checkbox checked={row.isExported} onChange={handleExportedChange}/>
            </div>,
            row.isExported
                ? <div key={key + ":new"} className={cls.PortCell}>
                    <PortPairInput
                        hostPort={row.newHost === "" ? null : Number(row.newHost)}
                        onHostPortChange={handleNewHostChange}
                        isCurrentPort={row.newHost !== "" && Number(row.newHost) === row.currentHost}
                        onValidityChange={(isValid) => onPortValidityChange(index, row.newHost, isValid)}
                    />
                </div>
                : <span key={key + ":unpublished"} className={cls.Muted}>Not exported</span>,
        ]
    }

    return (
        <div className={cls.PortMappingTableContainer}>
            <span className={cls.SectionTitle}>Ports</span>
            <div className={cls.Grid}>
                <span className={cls.Title}>Container port</span>
                <span className={cls.Title}>Host now</span>
                <span className={cls.Title}>Export</span>
                <span className={cls.Title}>Host new</span>
                {rows.flatMap(renderCells)}
            </div>
            {hasVolumes && <span className={cls.Note}>{VOLUMES_TEXT}</span>}
            {isInvalid && <span className={cn(cls.Note, cls.Danger)}>{INVALID_TEXT}</span>}
        </div>
    )
}
