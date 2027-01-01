interface Props {
    className?: string
}

export default function TempoIcon({className}: Props) {
    return (
        <svg
            className={className}
            aria-hidden="true"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth="2.2"
            strokeLinecap="round"
            strokeLinejoin="round"
            xmlns="http://www.w3.org/2000/svg"
        >
            <path d="M4 6h16"/>
            <path d="M8 12h9"/>
            <path d="M13 18h7"/>
        </svg>
    )
}
