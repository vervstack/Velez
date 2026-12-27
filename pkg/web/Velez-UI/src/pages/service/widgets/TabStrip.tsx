import cls from "@/pages/service/widgets/TabStrip.module.css";
import {ServiceTab, TabInfo, TABS, VCN_TABS} from "@/pages/service/widgets/tabs.ts";
import TabButton from "@/pages/service/widgets/TabButton.tsx";

interface Props {
    activeTab: ServiceTab;
    setActiveTab: (s: ServiceTab) => void;
    isVcnService: boolean;
    tabs?: TabInfo[];
}

export default function TabStrip({activeTab, setActiveTab, isVcnService, tabs}: Props) {
    const visibleTabs = tabs ?? (isVcnService ? VCN_TABS : TABS);
    return (
        <div className={cls.TabStripContainer}>
            {visibleTabs.map(function renderTab(t) {
                return (
                    <TabButton
                        key={t.id}
                        tab={t}
                        isActive={activeTab === t.id}
                        setActiveTab={setActiveTab}
                    />
                );
            })}
        </div>
    );
}
