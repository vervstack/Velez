interface Props {
    className?: string
}

export default function SettingsIcon({className}: Props) {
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
            <circle cx="12" cy="12" r="6"/>
            <circle cx="12" cy="12" r="2.5"/>
            <path d="M12 2v4M12 18v4M2 12h4M18 12h4"/>
            <path d="M4.9 4.9l2.8 2.8M16.3 16.3l2.8 2.8M4.9 19.1l2.8-2.8M16.3 7.7l2.8-2.8"/>
        </svg>
    )
}
