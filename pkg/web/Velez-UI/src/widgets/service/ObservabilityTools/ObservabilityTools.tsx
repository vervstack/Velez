import cls from "@/widgets/service/ObservabilityTools/ObservabilityTools.module.css";

export default function ObservabilityTools() {
    const tools = ["Logs", "Metrics", "Traces", "Errors", "Git"];
    return <div className={cls.ObservabilityToolsContainer}>
        {tools.map(tool => <div key={tool} className={cls.ToolCard} aria-disabled="true" title="Not available yet">{tool}</div>)}
    </div>;
}
