import {ComponentType} from "react";

import cls from "@/widgets/service/ObservabilityTools/ObservabilityTools.module.css";
import TerminalIcon from "@/components/base/icons/TerminalIcon.tsx";
import BarChartIcon from "@/components/base/icons/BarChartIcon.tsx";
import ActivityIcon from "@/components/base/icons/ActivityIcon.tsx";
import AlertTriangleIcon from "@/components/base/icons/AlertTriangleIcon.tsx";
import GitBranchIcon from "@/components/base/icons/GitBranchIcon.tsx";

interface Tool {
    label: string;
    Icon: ComponentType<{className?: string}>;
}

const tools: Tool[] = [
    {label: "Logs", Icon: TerminalIcon},
    {label: "Metrics", Icon: BarChartIcon},
    {label: "Traces", Icon: ActivityIcon},
    {label: "Errors", Icon: AlertTriangleIcon},
    {label: "Git", Icon: GitBranchIcon},
];

export default function ObservabilityTools() {
    return <div className={cls.ObservabilityToolsContainer}>
        {tools.map(({label, Icon}) => (
            <div key={label} className={cls.ToolCard} aria-disabled="true"
                data-tooltip-id="root-tooltip" data-tooltip-content="not available">
                <span className={cls.ToolIcon}><Icon/></span>
                <span className={cls.ToolLabel}>{label}</span>
            </div>
        ))}
    </div>;
}
