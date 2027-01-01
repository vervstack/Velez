interface Props {
    className?: string
}

export default function KafkaIcon({className}: Props) {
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
            <circle cx="6" cy="6" r="2.5"/>
            <circle cx="6" cy="18" r="2.5"/>
            <circle cx="18" cy="12" r="2.5"/>
            <path d="M6 8.5v7"/>
            <path d="M8.2 7.5 15.8 11"/>
            <path d="M8.2 16.5 15.8 13"/>
        </svg>
    )
}
