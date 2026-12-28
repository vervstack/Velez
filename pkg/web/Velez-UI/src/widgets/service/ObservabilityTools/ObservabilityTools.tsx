import {ComponentType} from "react";
import cn from "classnames";

import cls from "@/widgets/service/ObservabilityTools/ObservabilityTools.module.css";
import TerminalIcon from "@/components/base/icons/TerminalIcon.tsx";
import BarChartIcon from "@/components/base/icons/BarChartIcon.tsx";
import ActivityIcon from "@/components/base/icons/ActivityIcon.tsx";
import AlertTriangleIcon from "@/components/base/icons/AlertTriangleIcon.tsx";
import GitBranchIcon from "@/components/base/icons/GitBranchIcon.tsx";

interface Tool {
    label: string;
    Icon: ComponentType<{className?: string}>;
    colorClass: string;
}

const tools: Tool[] = [
    {label: "Logs", Icon: TerminalIcon, colorClass: cls.Logs},
    {label: "Metrics", Icon: BarChartIcon, colorClass: cls.Metrics},
    {label: "Traces", Icon: ActivityIcon, colorClass: cls.Traces},
    {label: "Errors", Icon: AlertTriangleIcon, colorClass: cls.Errors},
    {label: "Git", Icon: GitBranchIcon, colorClass: cls.Git},
];

export default function ObservabilityTools() {
    return <div className={cls.ObservabilityToolsContainer}>
        {tools.map(({label, Icon, colorClass}) => (
            <div key={label} className={cn(cls.ToolCard, colorClass)} aria-disabled="true" title="Not available yet">
                <span className={cls.ToolIcon}><Icon/></span>
                <span className={cls.ToolLabel}>{label}</span>
            </div>
        ))}
    </div>;
}
