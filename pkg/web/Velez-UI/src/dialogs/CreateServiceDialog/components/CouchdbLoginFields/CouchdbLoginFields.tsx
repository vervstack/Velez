import {Input} from "@vervstack/chures"

import cls from "@/dialogs/CreateServiceDialog/components/CouchdbLoginFields/CouchdbLoginFields.module.css"

const HINT = "Prefilled from the container's COUCHDB_USER / COUCHDB_PASSWORD env when present and verified before " +
    "anything changes. Fields left blank fall back to those env values."

interface Props {
    username: string
    password: string
    onUsernameChange(username: string): void
    onPasswordChange(password: string): void
}

export default function CouchdbLoginFields({username, password, onUsernameChange, onPasswordChange}: Props) {
    return (
        <div className={cls.CouchdbLoginFieldsContainer}>
            <span className={cls.Hint}>{HINT}</span>
            <Input label="Admin username" value={username} setValue={onUsernameChange}/>
            <Input label="Admin password" type="password" value={password} setValue={onPasswordChange}/>
        </div>
    )
}
