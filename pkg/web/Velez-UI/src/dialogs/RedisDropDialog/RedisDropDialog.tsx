import {useNavigate} from "react-router-dom"
import {ConfirmDialog} from "@vervstack/chures"

import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import {Routes} from "@/app/router/Routes.ts"
import {aasRouteForLabels} from "@/processes/mappings/aasRoutes.ts"
import {DropRedisInstanceMutation} from "@/processes/queries/redis.ts"

interface Props {
    serviceName: string
}

export default function RedisDropDialog({serviceName}: Props) {
    const {CloseDialog} = useDialog()
    const toaster = useToaster()
    const navigate = useNavigate()
    const dropInstance = DropRedisInstanceMutation()

    const message = `${serviceName} will be removed and its dedicated data volume permanently deleted. ` +
        "Dropping a replica does not delete its master's data volume."

    function handleConfirm() {
        return dropInstance.mutateAsync(serviceName)
            .then(() => {
                CloseDialog()
                const target = aasRouteForLabels(["service-redis"]) ?? Routes.Redis
                navigate(target)
            })
            .catch(toaster.catchGrpc)
    }

    return (
        <ConfirmDialog
            danger
            title="Drop Redis instance?"
            message={message}
            confirmLabel="Drop"
            onConfirm={handleConfirm}
            onClose={CloseDialog}
        />
    )
}
