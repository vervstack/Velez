interface Props {
    className?: string
}

export default function VictoriaMetricsIcon({className}: Props) {
    return (
        <svg className={className} aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor"
             strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" xmlns="http://www.w3.org/2000/svg">
            <path d="M3 16l4-8 4 6 4-10 4 12"/><path d="M3 20h18"/>
        </svg>
    )
}
