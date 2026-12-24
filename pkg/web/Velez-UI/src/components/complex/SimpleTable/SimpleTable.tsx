import type {ReactNode} from "react"

import cls from "@/components/complex/SimpleTable/SimpleTable.module.css"
import ThreeDotMenu from "@/components/complex/ThreeDotMenu/ThreeDotMenu.tsx"
import type {MenuAction} from "@/components/complex/ThreeDotMenu/ThreeDotMenu.tsx"

export interface SimpleTableColumn { label: string; width?: string }
export interface SimpleTableRow { key: string; cells: ReactNode[]; actions?: MenuAction[] }
export interface SimpleTableProps {
    columns: SimpleTableColumn[]
    rows: SimpleTableRow[]
    onAdd?: () => void
    addLabel?: string
    emptyText?: string
    actionsWidth?: string
    toolbarLeft?: ReactNode
}

export default function SimpleTable({
    columns, rows, onAdd, addLabel, emptyText = "No items yet.", actionsWidth, toolbarLeft,
}: SimpleTableProps) {
    return <div className={cls.SimpleTableContainer}>
        {(onAdd || toolbarLeft) && <div className={cls.Toolbar}>
            <div>{toolbarLeft}</div>
            {onAdd && <button type="button" className={cls.Add} onClick={onAdd}
                aria-label={addLabel || "Add"} title={addLabel || "Add"}>+</button>}
        </div>}
        <table>
            <colgroup>
                {columns.map((column, index) => <col key={index} style={{width: column.width}}/>)}
                <col style={{width: actionsWidth || "5rem"}}/>
            </colgroup>
            <thead><tr>{columns.map((column, index) => <th key={index}>{column.label}</th>)}<th>Actions</th></tr></thead>
            <tbody>{rows.map(row => <tr key={row.key}>
                {row.cells.map((cell, index) => <td key={index}>{cell}</td>)}
                <td>{row.actions && row.actions.length > 0 && <ThreeDotMenu actions={row.actions}/>}</td>
            </tr>)}</tbody>
        </table>
        {rows.length === 0 && <p>{emptyText}</p>}
    </div>
}
