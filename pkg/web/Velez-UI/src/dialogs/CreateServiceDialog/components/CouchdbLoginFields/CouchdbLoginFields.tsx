import {Input} from "@vervstack/chures"

import cls from "@/dialogs/CreateServiceDialog/components/CouchdbLoginFields/CouchdbLoginFields.module.css"

const HINT = "Admin credentials are verified against the running CouchDB before anything is changed. " +
    "Fields left blank use the container's COUCHDB_USER / COUCHDB_PASSWORD or the defaults."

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
