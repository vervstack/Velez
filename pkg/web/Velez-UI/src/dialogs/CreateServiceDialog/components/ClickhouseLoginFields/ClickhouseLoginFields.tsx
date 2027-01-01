import {Input} from "@vervstack/chures"

import cls from "@/dialogs/CreateServiceDialog/components/ClickhouseLoginFields/ClickhouseLoginFields.module.css"

const HINT = "Prefilled from the container's CLICKHOUSE_USER / CLICKHOUSE_PASSWORD env. Password is verified inside the " +
    "container before anything changes. If the container allows passwordless default access, Velez generates a password on recreate."

interface Props {
    username: string
    password: string
    onUsernameChange(username: string): void
    onPasswordChange(password: string): void
}

export default function ClickhouseLoginFields({username, password, onUsernameChange, onPasswordChange}: Props) {
    return (
        <div className={cls.ClickhouseLoginFieldsContainer}>
            <span className={cls.Hint}>{HINT}</span>
            <Input label="Admin username" value={username} setValue={onUsernameChange}/>
            <Input label="Admin password" type="password" value={password} setValue={onPasswordChange}/>
        </div>
    )
}
