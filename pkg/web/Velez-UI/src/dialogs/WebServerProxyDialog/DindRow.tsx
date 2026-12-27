import Button from "@/components/base/Button.tsx"
import Input from "@/components/base/Input.tsx"
import cls from "@/dialogs/WebServerProxyDialog/WebServerProxyDialog.module.css"

interface Props {
    port: string
    setPort: (value: string) => void
    addDind: () => void
    disabled: boolean
}

export default function DindRow({port, setPort, addDind, disabled}: Props) {
    return <div className={cls.Target}>
        <Input label="DinD inner port" inputValue={port} onChange={setPort}/>
        <Button variant="secondary" onClick={addDind} disabled={disabled}>Use DinD</Button>
    </div>
}
