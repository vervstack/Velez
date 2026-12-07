import {useDialog} from '@/app/hooks/dialog/Dialog.tsx'
import {useEnvironmentStore} from '@/app/hooks/environment/Environment.ts'
import {useToaster} from '@/app/hooks/toaster/Toaster.ts'
import Button from '@/components/base/Button.tsx'
import CreateCronDialog from '@/dialogs/CreateCronDialog/CreateCronDialog.tsx'
import {useCronMutations, useCronsQuery} from '@/processes/queries/crons.ts'
import {formatSchedule} from './formatSchedule'
import cls from './CronsSection.module.css'

interface Props { serviceName: string }

export default function CronsSection({serviceName}: Props) {
    const environment = useEnvironmentStore(state => state.selectedEnvironment)
    const {OpenDialog} = useDialog()
    const toaster = useToaster()
    const query = useCronsQuery(serviceName, environment)
    const {run, remove} = useCronMutations(serviceName, environment)

    function handleAdd() {
        OpenDialog(<CreateCronDialog serviceName={serviceName} environment={environment}/>)
    }

    function handleRun(name: string) {
        run.mutateAsync({name, serviceName, environment}).catch(toaster.catchGrpc)
    }

    function handleDelete(name: string) {
        remove.mutateAsync({name, serviceName, environment}).catch(toaster.catchGrpc)
    }

    return <section className={cls.Section} aria-label="Crons">
        <div className={cls.Header}>
            <div><h2>Crons</h2><p>Scheduled containers for this service</p></div>
            <Button onClick={handleAdd} disabled={!environment}>Add cron</Button>
        </div>
        {query.isError ? <p className={cls.Empty}>Could not load crons.</p> : query.isLoading ?
            <p className={cls.Empty}>Loading crons…</p> : !query.data?.cronJobs?.length ?
                <p className={cls.Empty}>No crons configured</p> :
                <div className={cls.Grid}>{query.data.cronJobs.map(cron => <article className={cls.Card} key={cron.name} id={`cron-${cron.name ?? ""}`}>
                    <div className={cls.CardHeader}>
                        <strong>{cron.name}</strong>
                        <span className={cls.Status}>{cron.lastRun?.status || 'Not run'}</span>
                    </div>
                    <p>{formatSchedule(cron.schedule ?? '')}</p>
                    <div className={cls.Actions}>
                        <Button sm onClick={() => handleRun(cron.name ?? '')} disabled={run.isPending}>Run now</Button>
                        <Button sm variant="danger" onClick={() => handleDelete(cron.name ?? '')} disabled={remove.isPending}>Delete</Button>
                    </div>
                </article>)}</div>}
    </section>
}
