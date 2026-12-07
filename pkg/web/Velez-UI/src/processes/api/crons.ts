import {CronAPI} from '@/app/api/velez/cron_api.pb'
import type {CreateCronJobRequest, DeleteCronJobRequest, ListCronJobsRequest, RunCronJobRequest} from '@/app/api/velez/cron_api.pb'
import {ApiService} from '@/processes/ApiService.ts'

class CronService extends ApiService {
    list(request: ListCronJobsRequest) {
        return this.execute(init => CronAPI.ListCronJobs(request, init))
    }

    create(request: CreateCronJobRequest) {
        return this.mutate(init => CronAPI.CreateCronJob(request, init))
    }

    delete(request: DeleteCronJobRequest) {
        return this.mutate(init => CronAPI.DeleteCronJob(request, init))
    }

    run(request: RunCronJobRequest) {
        return this.mutate(init => CronAPI.RunCronJob(request, init))
    }
}

export const cronService = new CronService()
