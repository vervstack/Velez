import {useMutation, useQuery, useQueryClient} from '@tanstack/react-query'
import type {CreateCronJobRequest, DeleteCronJobRequest, RunCronJobRequest} from '@/app/api/velez/cron_api.pb'
import {cronService} from '@/processes/api/crons.ts'

function cronKey(serviceName: string) {
    return ['crons', serviceName]
}

export function useCronsQuery(serviceName: string, environment: string) {
    return useQuery({
        queryKey: cronKey(serviceName),
        queryFn: () => cronService.list({serviceName, environment}),
        enabled: Boolean(serviceName),
        refetchInterval: 10000,
    })
}

export function useCronMutations(serviceName: string, _environment: string) {
    const client = useQueryClient()
    function refresh() {
        return client.invalidateQueries({queryKey: cronKey(serviceName)})
    }
    const create = useMutation({mutationFn: (request: CreateCronJobRequest) => cronService.create(request), onSuccess: refresh})
    const remove = useMutation({mutationFn: (request: DeleteCronJobRequest) => cronService.delete(request), onSuccess: refresh})
    const run = useMutation({mutationFn: (request: RunCronJobRequest) => cronService.run(request), onSuccess: refresh})
    return {create, remove, run}
}
