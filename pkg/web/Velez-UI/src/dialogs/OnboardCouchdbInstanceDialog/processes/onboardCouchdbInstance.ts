// eslint-disable-next-line @typescript-eslint/no-restricted-imports -- Task stream status enum only
import {TaskStatusStatus} from "@/app/api/velez"
import type {RegisterContainerRequest, TaskStatus} from "@/app/api/velez"
import {WatchTaskStream} from "@/processes/api/tasks.ts"
import {velezService} from "@/processes/api/velez.ts"

export async function onboardCouchdbInstance(request: RegisterContainerRequest): Promise<void> {
    const {entityId, action} = await velezService.registerContainer(request)
    if (!entityId || !action) throw new Error("Could not find the CouchDB onboarding task.")

    let task: TaskStatus | undefined
    await WatchTaskStream({entityId, action}, function handleStatus(status) {
        task = status
    })

    if (task?.status !== TaskStatusStatus.DONE) {
        throw new Error(task?.error || "CouchDB onboarding ended before completion was confirmed.")
    }
}
