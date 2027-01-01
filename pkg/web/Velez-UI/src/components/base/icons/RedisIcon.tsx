interface Props {
    className?: string
}

export default function RedisIcon({className}: Props) {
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
            <path d="M12 3 3 7.5l9 4.5 9-4.5L12 3Z"/>
            <path d="m3 12 9 4.5 9-4.5"/>
            <path d="m3 16.5 9 4.5 9-4.5"/>
        </svg>
    )
}
