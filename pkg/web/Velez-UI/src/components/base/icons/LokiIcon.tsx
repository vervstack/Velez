interface Props {
    className?: string
}

export default function LokiIcon({className}: Props) {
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
            <path d="M4 6h16"/>
            <path d="M4 11h10"/>
            <path d="M4 16h6"/>
            <path d="M16 11l4 5-4 4"/>
        </svg>
    )
}
