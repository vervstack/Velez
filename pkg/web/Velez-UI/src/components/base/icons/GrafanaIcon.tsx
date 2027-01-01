interface Props {
    className?: string
}

export default function GrafanaIcon({className}: Props) {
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
            <path d="M20.8 12C20.5 7.2 16.3 3.8 12 4.1 7.7 4.4 4.7 8.2 5 12s3.7 6.4 7 6.1c3.3-.4 5.5-3.3 5.1-6.1-.3-2.8-2.8-4.5-5.1-4.2-2.3.3-3.6 2.4-3.3 4.2.3 1.8 2 2.7 3.3 2.4"/>
            <circle cx="12" cy="12" r="1.2" fill="currentColor" stroke="none"/>
        </svg>
    )
}
