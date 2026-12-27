import type {DindContainer} from "@/app/api/velez/dind_api.pb"

export default function DindContainerRow({container}: {container: DindContainer}) {
    return <tr>
        <td>{container.name || container.id?.slice(0, 12)}</td>
        <td>{container.image || "-"}</td>
        <td>{container.state || "-"}</td>
        <td>{container.status || "-"}</td>
        <td>{container.ports || "-"}</td>
        <td>{container.createdAt ? new Date(container.createdAt as never).toLocaleString() : "-"}</td>
    </tr>
}
