import Button from "@/components/base/Button.tsx"
import Input from "@/components/base/Input.tsx"
import cls from "@/dialogs/WebServerProxyDialog/WebServerProxyDialog.module.css"
import type {ProxyMode} from "@/dialogs/WebServerProxyDialog/processes/config.ts"

interface Props {
    target: string
    index: number
    mode: ProxyMode
    removable: boolean
    onChange: (value: string) => void
    onRemove: () => void
}

export default function TargetRow({target, index, mode, removable, onChange, onRemove}: Props) {
    return <div className={cls.Target}>
        <Input
            label={mode === "reverse" ? "Target host:port" : `Backend ${index + 1} host:port`}
            inputValue={target} onChange={onChange}
        />
        {mode === "subdomain" && removable && <Button variant="secondary" onClick={onRemove}>Remove</Button>}
    </div>
}
