import {useState} from 'react'
import {Input} from '@vervstack/chures'
import {useDialog} from '@/app/hooks/dialog/Dialog.tsx'
import {useToaster} from '@/app/hooks/toaster/Toaster.ts'
import Button from '@/components/base/Button.tsx'
import DialogShell from '@/components/DialogShell/DialogShell.tsx'
import {useCronMutations} from '@/processes/queries/crons.ts'
import {validateCronName} from "@/processes/mappings/instanceName.ts"
import cls from './CreateCronDialog.module.css'

interface Props {
    serviceName: string
    environment: string
}

interface EnvEntry { key: string; value: string }

function parseCommand(value: string): string[] | undefined {
    try {
        const parsed: unknown = JSON.parse(value)
        if (Array.isArray(parsed) && parsed.every(item => typeof item === 'string')) return parsed
    } catch {
        return undefined
    }
    return undefined
}

export default function CreateCronDialog({serviceName, environment}: Props) {
    const [name, setName] = useState('')
    const [isNameTouched, setIsNameTouched] = useState(false)
    const [schedule, setSchedule] = useState('')
    const [image, setImage] = useState('')
    const [command, setCommand] = useState('[]')
    const [entries, setEntries] = useState<EnvEntry[]>([])
    const [containerName, setContainerName] = useState('')
    const [hookCommand, setHookCommand] = useState('[]')
    const {CloseDialog} = useDialog()
    const toaster = useToaster()
    const {create} = useCronMutations(serviceName, environment)
    const parsedCommand = parseCommand(command)
    const parsedHook = parseCommand(hookCommand)
    const hasHook = Boolean(containerName.trim())
    const nameError = validateCronName(name)
    const canSubmit = Boolean(!nameError && name.trim() && schedule.trim() && image.trim() && parsedCommand && (!hasHook || parsedHook?.length))
        && entries.every(entry => entry.key.trim()) && !create.isPending

    function updateEntry(index: number, entry: EnvEntry) {
        setEntries(current => current.map((item, itemIndex) => itemIndex === index ? entry : item))
    }

    function handleCreate() {
        if (!canSubmit || !parsedCommand) return
        const env = Object.fromEntries(entries.map(entry => [entry.key, entry.value]))
        const onSuccess = hasHook && parsedHook ? [{exec: {containerName, command: parsedHook}}] : []
        create.mutateAsync({cronJob: {name, serviceName, environment, schedule, image, command: parsedCommand, env, onSuccess}})
            .then(CloseDialog)
            .catch(toaster.catchGrpc)
    }

    return <div className={cls.CreateCronDialogContainer}>
        <DialogShell title="Add cron" onClose={CloseDialog}>
            <div className={cls.Fields}>
                <Input label="Name" value={name} setValue={setName} onBlur={() => setIsNameTouched(true)}
                       error={nameError || (isNameTouched && !name ? "Name is required" : undefined)}/>
                <Input label="Schedule (UTC)" value={schedule} setValue={setSchedule} placeholder="0 3 * * *"/>
                <Input label="Image" value={image} setValue={setImage}/>
                <Input label="Command (JSON array)" value={command} setValue={setCommand}/>
                <h3>Environment</h3>
                {entries.map((entry, index) => <div className={cls.EnvRow} key={index}>
                    <Input label="Key" value={entry.key} setValue={value => updateEntry(index, {...entry, key: value})}/>
                    <Input label="Value" value={entry.value} setValue={value => updateEntry(index, {...entry, value})}/>
                    <Button onClick={() => setEntries(current => current.filter((_, itemIndex) => itemIndex !== index))} ariaLabel="Remove environment variable">Remove</Button>
                </div>)}
                <Button onClick={() => setEntries(current => [...current, {key: '', value: ''}])}>Add variable</Button>
                <h3>On success (optional)</h3>
                <Input label="Container name" value={containerName} setValue={setContainerName}/>
                <Input label="Command (JSON array)" value={hookCommand} setValue={setHookCommand}/>
            </div>
            <div className={cls.Actions}>
                <Button onClick={CloseDialog} disabled={create.isPending}>Cancel</Button>
                <Button variant="primary" onClick={handleCreate} disabled={!canSubmit}>Add cron</Button>
            </div>
        </DialogShell>
    </div>
}
