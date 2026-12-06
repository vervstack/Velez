import cls from "@/pages/vcn/components/VcnManagement.module.css"
import {Button} from "@vervstack/chures"

import type {NetworkApiKey} from "@/app/api/velez/verv_closed_network.pb"
import {confirmVcnAction} from "@/pages/vcn/processes/confirmVcnAction.tsx"
import {formatContainerTimestamp} from "@/processes/mappings/containers.ts"

interface Props {
    apiKey: NetworkApiKey
    isExpiryPending: boolean
    onExpire: (prefix: string) => Promise<unknown>
}

export default function VcnApiKeyRow({apiKey, isExpiryPending, onExpire}: Props) {
    const prefix = apiKey.prefix ?? ""

    function handleExpire() {
        confirmVcnAction({
            title: "Expire API key?",
            message: `Requests using the key starting with ${prefix} will lose API access.`,
            confirmLabel: "Expire API key",
            onConfirm: () => onExpire(prefix),
        })
    }

    function renderAction() {
        return (
            <Button
                variant="danger"
                onClick={handleExpire}
                disabled={!prefix || isExpiryPending}
                aria-label={`Expire API key ${prefix}`}
            >
                Expire
            </Button>
        )
    }

    return (
        <tr>
            <th className={cls.Mono} scope="row">{prefix || "—"}</th>
            <td>{formatContainerTimestamp(apiKey.createdAt)}</td>
            <td>{formatContainerTimestamp(apiKey.expiration)}</td>
            <td>{formatContainerTimestamp(apiKey.lastSeen)}</td>
            <td>{renderAction()}</td>
        </tr>
    )
}
