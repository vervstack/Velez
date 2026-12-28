import {Input} from '@vervstack/chures'

import cls from '@/components/filters/FilterBar.module.css'

interface Props {
    value: string
    onChange: (value: string) => void
    placeholder?: string
    ariaLabel: string
}

export default function FilterSearch({value, onChange, placeholder, ariaLabel}: Props) {
    return (
        <Input
            className={cls.search}
            value={value}
            setValue={onChange}
            placeholder={placeholder}
            aria-label={ariaLabel}
            startIcon={<span className={cls.searchIcon} aria-hidden="true">⌕</span>}
        />
    )
}
