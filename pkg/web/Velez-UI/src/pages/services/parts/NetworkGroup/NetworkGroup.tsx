import cls from "@/pages/services/parts/NetworkGroup/NetworkGroup.module.css"
import type {DockerContainer} from "@/app/api/velez"
import ContainerCard from "@/pages/services/parts/ContainerCard/ContainerCard.tsx"

interface Props {
    root: DockerContainer
    members: DockerContainer[]
    onOpen: (id: string) => void
    onFilterByService: (serviceName: string) => void
}

export default function NetworkGroup({root, members, onOpen, onFilterByService}: Props) {
    const networkNames = (root.networks ?? [])
        .map(function toName(bind) {
            return bind.networkName ?? ""
        })
        .filter(Boolean)
        .join(", ")

    return (
        <div className={cls.NetworkGroupContainer}>
            <div className={cls.Header}>
                <span className={cls.Caption}>
                    Shared network{networkNames && `: ${networkNames}`}
                </span>
            </div>
            <div className={cls.Cards}>
                <ContainerCard container={root} onOpen={onOpen} onFilterByService={onFilterByService} isRegisterHidden/>
                {members.map(function renderMember(member) {
                    return (
                        <ContainerCard
                            key={member.id}
                            container={member}
                            onOpen={onOpen}
                            onFilterByService={onFilterByService}
                            isRegisterHidden
                        />
                    )
                })}
            </div>
        </div>
    )
}
