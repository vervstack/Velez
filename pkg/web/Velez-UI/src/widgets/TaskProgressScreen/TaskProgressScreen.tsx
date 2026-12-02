import {useEffect, useState} from "react"
import cn from "classnames"

import {TaskStatus, TaskStatusStatus, WatchTaskRequest} from "@/app/api/velez"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import Button from "@/components/base/Button.tsx"
import ProgressStepChip from "@/widgets/TaskProgressScreen/components/ProgressStepChip/ProgressStepChip.tsx"
import cls from "@/widgets/TaskProgressScreen/TaskProgressScreen.module.css"
import {WatchTaskStream} from "@/processes/api/tasks.ts"

// WatchableTaskStart is the entity_id/action pair TasksApi.WatchTask needs -
// any job-engine RPC that enqueues a task and returns immediately (
// EnablePluginResponse, CreateRegistryInstanceResponse, ...) satisfies this
// shape structurally.
interface WatchableTaskStart {
    entityId?: string
    action?: string
}

interface Props {
    title: string
    metaLine: string
    metaLineSecondary?: string

    start(): Promise<WatchableTaskStart>

    onTaskDone?(): Promise<void>

    onSuccess?(): void

    onClose(): void

    onBack?(): void

    onError?(message: string): void

    formatError?(message: string): string
}

type ProgressPhase = "pending" | "running" | "done" | "failed"

function phaseEyebrow(phase: ProgressPhase): string {
    if (phase === "done") {
        return "success"
    }
    if (phase === "failed") {
        return "failed"
    }
    return "deploying"
}

function headerTitle(title: string, taskId: string | undefined): string {
    return taskId ? `${title} · Task #${taskId}` : `${title}…`
}

function eyebrowModifierClass(phase: ProgressPhase): string {
    if (phase === "done") {
        return cls.done
    }
    if (phase === "failed") {
        return cls.failed
    }
    return ""
}

export default function TaskProgressScreen({
    title,
    metaLine,
    metaLineSecondary,
    start,
    onTaskDone,
    onSuccess,
    onClose,
    onBack,
    onError,
    formatError,
}: Props) {
    const [phase, setPhase] = useState<ProgressPhase>("pending")
    const [error, setError] = useState<string | undefined>(undefined)
    const [taskStatus, setTaskStatus] = useState<TaskStatus | undefined>(undefined)

    useEffect(() => {
        let cancelled = false

        let finalStatus: TaskStatusStatus | undefined
        let finalError: string | undefined

        function onStatus(status: TaskStatus) {
            finalStatus = status.status
            finalError = status.error
            if (cancelled) {
                return
            }
            setTaskStatus(status)
            if (status.status === TaskStatusStatus.RUNNING) {
                setPhase("running")
            }
        }

        start()
            .then((res) => {
                const watchReq: WatchTaskRequest = {entityId: res.entityId, action: res.action}
                return WatchTaskStream(watchReq, onStatus)
            })
            .then(async () => {
                if (finalStatus === TaskStatusStatus.FAILED) {
                    throw new Error(finalError || "Task failed")
                }
                if (onTaskDone) {
                    if (finalStatus !== TaskStatusStatus.DONE) {
                        throw new Error("Task progress ended before completion was confirmed")
                    }
                    await onTaskDone()
                }
                if (cancelled) {
                    return
                }
                onSuccess?.()
                setPhase("done")
            })
            .catch((err: Error) => {
                if (cancelled) {
                    return
                }
                setPhase("failed")
                const message = formatError ? formatError(err.message) : err.message
                setError(message)
                useToaster.getState().catchGrpc(new Error(message))
                onError?.(message)
            })

        return () => {
            cancelled = true
        }
    }, [])

    const jobs = taskStatus?.jobs
    const hasSteps = jobs !== undefined && jobs.length > 0

    return (
        <div className={cls.ProgressContainer}>
            <div className={cls.HeaderWrapper}>
                {(phase === "pending" || phase === "running") && (
                    <span className={cn(cls.Glyph, cls.Spinner)}/>
                )}
                {phase === "done" && <span className={cn(cls.Glyph, cls.SuccessMark)}>✓</span>}
                {phase === "failed" && <span className={cn(cls.Glyph, cls.FailureMark)}>!</span>}

                <span className={cn(cls.Eyebrow, eyebrowModifierClass(phase))}>{phaseEyebrow(phase)}</span>
                <span className={cls.Title}>{headerTitle(title, taskStatus?.taskId)}</span>

                <span className={cls.MetaLine}>{metaLine}</span>
                {metaLineSecondary && (
                    <span className={cn(cls.MetaLine, cls.MetaLineSecondary)}>{metaLineSecondary}</span>
                )}
            </div>

            {hasSteps && (
                <div className={cls.StepsWrapper}>
                    {jobs.map((job, idx) => (
                        <ProgressStepChip
                            key={job.name ?? idx}
                            index={idx + 1}
                            name={job.name ?? ""}
                            status={job.status}
                        />
                    ))}
                </div>
            )}

            {(phase === "done" || phase === "failed") && (
                <div className={cls.ActionsWrapper}>
                    {phase === "failed" && error && <span className={cls.ErrorText}>{error}</span>}
                    {phase === "done" && <Button variant="primary" onClick={onClose}>Done</Button>}
                    {phase === "failed" && onBack && <Button variant="primary" onClick={onBack}>Back to form</Button>}
                    {phase === "failed" && <Button variant="secondary" onClick={onClose}>Close</Button>}
                </div>
            )}
        </div>
    )
}
