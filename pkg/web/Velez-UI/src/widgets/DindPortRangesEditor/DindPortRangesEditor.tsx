import {Input} from "@vervstack/chures"

import cls from "@/widgets/DindPortRangesEditor/DindPortRangesEditor.module.css"
import Button from "@/components/base/Button.tsx"
import {makeRange} from "@/widgets/DindPortRangesEditor/processes/portRanges.ts"
import type {PortRow} from "@/widgets/DindPortRangesEditor/processes/portRanges.ts"

interface Props {
    rows: PortRow[]
    onChange(rows: PortRow[]): void
    disabled?: boolean
}

export default function DindPortRangesEditor({rows, onChange, disabled}: Props) {
    function replace(index: number, row: PortRow) {
        onChange(rows.map((item, i) => i === index ? row : item))
    }

    return (
        <div className={cls.DindPortRangesEditorContainer}>
            {rows.length === 0 && <p>No ports exposed on host by default.</p>}
            {rows.map((row, index) => (
                <div className={cls.Row} key={index}>
                    {row.kind === "single" ? (
                        <Input aria-label="Port" value={row.port} disabled={disabled}
                               setValue={(port) => replace(index, {kind: "single", port})}/>
                    ) : (
                        <div className={cls.RangeInputs}>
                            <Input aria-label="Port range from" value={row.from} disabled={disabled}
                                   setValue={(from) => replace(index, {...row, from})}/>
                            <span>-</span>
                            <Input aria-label="Port range to" value={row.to} disabled={disabled}
                                   setValue={(to) => replace(index, {...row, to})}/>
                        </div>
                    )}
                    {row.kind === "single" && /^\d+$/.test(row.port.trim()) && (
                        <Button sm disabled={disabled} onClick={() => replace(index, makeRange(row))}>
                            Make a range
                        </Button>
                    )}
                    <Button sm disabled={disabled}
                            ariaLabel={row.kind === "single" ? "Remove port" : "Remove port range"}
                            onClick={() => onChange(rows.filter((_item, i) => i !== index))}>Remove</Button>
                </div>
            ))}
            <Button sm disabled={disabled} onClick={() => onChange([...rows, {kind: "single", port: ""}])}>
                Add port / range
            </Button>
            <p>Ports map 1:1: host port = container namespace port (TCP).</p>
        </div>
    )
}
