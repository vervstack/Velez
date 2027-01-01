interface Props {
    className?: string
}

export default function ClickhouseIcon({className}: Props) {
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
            <path d="M3 4v16"/>
            <path d="M7 4v16"/>
            <path d="M11 4v12"/>
            <path d="M15 4v16"/>
            <path d="M19 4v8"/>
            <path d="M22 4v12"/>
        </svg>
    )
}
