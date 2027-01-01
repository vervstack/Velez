interface Props {
    className?: string
}

export default function LokiIcon({className}: Props) {
    return (
        <svg className={className} aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor"
             strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" xmlns="http://www.w3.org/2000/svg">
            <path d="M3 18h18"/><path d="M4 14l4-6 4 4 4-8 4 8"/>
        </svg>
    )
}
