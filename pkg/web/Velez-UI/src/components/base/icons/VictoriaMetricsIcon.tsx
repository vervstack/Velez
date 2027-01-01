interface Props {
    className?: string
}

export default function VictoriaMetricsIcon({className}: Props) {
    return (
        <svg
            className={className}
            aria-hidden="true"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth="2"
            strokeLinecap="round"
            strokeLinejoin="round"
            xmlns="http://www.w3.org/2000/svg"
        >
            <path d="M5 11v5"/>
            <path d="M9.5 6v10"/>
            <path d="M14 13v3"/>
            <path d="M18.5 8v8"/>
            <path d="M3 20h18"/>
        </svg>
    )
}
