interface Props {
    className?: string
}

export default function TempoIcon({className}: Props) {
    return (
        <svg className={className} aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor"
             strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" xmlns="http://www.w3.org/2000/svg">
            <circle cx="12" cy="12" r="8"/><path d="M12 7v5l3 2"/>
        </svg>
    )
}
