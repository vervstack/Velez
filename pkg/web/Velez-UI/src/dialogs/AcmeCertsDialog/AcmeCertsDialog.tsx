import {useState} from 'react'
import {Input} from '@vervstack/chures'
import {useMutation, useQueryClient} from '@tanstack/react-query'
import {useDialog} from '@/app/hooks/dialog/Dialog.tsx'
import {useToaster} from '@/app/hooks/toaster/Toaster.ts'
import Button from '@/components/base/Button.tsx'
import DialogShell from '@/components/DialogShell/DialogShell.tsx'
import {webServerService} from '@/processes/api/webserver.ts'
import {useCronsQuery} from '@/processes/queries/crons.ts'
import cls from './AcmeCertsDialog.module.css'

interface Props {
    serviceName: string
    environment: string
}

function commandValues(command: string[], flag: string): string[] {
    return command.flatMap((arg, index) => arg === flag && command[index + 1] ? [command[index + 1]] : [])
}

export default function AcmeCertsDialog({serviceName, environment}: Props) {
    const {CloseDialog} = useDialog()
    const toaster = useToaster()
    const client = useQueryClient()
    const crons = useCronsQuery(serviceName, environment)
    const cron = crons.data?.cronJobs?.find(item => item.name === `${serviceName}-acme`)
    const command = cron?.command ?? []
    const [domains, setDomains] = useState<string | undefined>()
    const [email, setEmail] = useState<string | undefined>()
    const currentDomains = domains ?? commandValues(command, '-d').join('\n')
    const currentEmail = email ?? commandValues(command, '--email')[0] ?? ''
    const domainList = currentDomains.split('\n').map(domain => domain.trim()).filter(Boolean)
    const refresh = () => client.invalidateQueries({queryKey: ['crons', serviceName, environment]})
    const enable = useMutation({mutationFn: () => webServerService.enableAcmeCerts({name: serviceName, environment, domains: domainList, email: currentEmail.trim()}), onSuccess: refresh})
    const disable = useMutation({mutationFn: () => webServerService.disableAcmeCerts({name: serviceName, environment}), onSuccess: refresh})
    const isPending = enable.isPending || disable.isPending

    function handleEnable() {
        enable.mutateAsync().catch(toaster.catchGrpc)
    }

    function handleDisable() {
        disable.mutateAsync().catch(toaster.catchGrpc)
    }

    return <div className={cls.Container}>
        <DialogShell title="Certs (ACME)" onClose={CloseDialog}>
            <div className={cls.Fields}>
                <p>Configure nginx to serve <code>/.well-known/acme-challenge</code> from <code>/var/www/certbot</code> before enabling certificates.</p>
                <label htmlFor="acme-domains">Domains (one per line)</label>
                <textarea id="acme-domains" className={cls.Domains} value={currentDomains} onChange={event => setDomains(event.target.value)} />
                <Input label="Email" value={currentEmail} setValue={setEmail}/>
                {crons.isError && <p>Could not load cron status.</p>}
                {cron && <p>Renewal cron: <a href={`#cron-${encodeURIComponent(cron.name ?? '')}`} onClick={CloseDialog}>{cron.name}</a> ({cron.lastRun?.status || 'Not run'})</p>}
                {cron && <p>Disabling keeps the certificate volume.</p>}
            </div>
            <div className={cls.Actions}>
                {cron && <Button variant="danger" onClick={handleDisable} disabled={isPending}>Disable</Button>}
                <Button onClick={CloseDialog} disabled={isPending}>Close</Button>
                <Button variant="primary" onClick={handleEnable} disabled={isPending || crons.isLoading || crons.isError || !domainList.length || !currentEmail.trim()}>{cron ? 'Update' : 'Enable'}</Button>
            </div>
        </DialogShell>
    </div>
}
