import cls from "@/pages/service/widgets/DindContainersTab.module.css"
import type {DindContainer} from "@/app/api/velez/dind_api.pb"
import DindContainerHeader from "@/pages/service/widgets/DindContainerHeader.tsx"
import DindContainerRow from "@/pages/service/widgets/DindContainerRow.tsx"

export default function DindContainerTable({containers}: {containers: DindContainer[]}) {
    return <div className={cls.TableWrapper}>
        <table className={cls.Table}>
            <colgroup><col style={{width: "20%"}}/><col style={{width: "22%"}}/><col style={{width: "10%"}}/>
                <col style={{width: "18%"}}/><col style={{width: "20%"}}/><col style={{width: "10%"}}/></colgroup>
            <thead><DindContainerHeader/></thead>
            <tbody>{containers.map((item, index) =>
                <DindContainerRow key={item.id || index} container={item}/>)}</tbody>
        </table>
    </div>
}

