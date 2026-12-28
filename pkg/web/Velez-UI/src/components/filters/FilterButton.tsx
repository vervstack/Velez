import {ReactNode} from 'react'

import Button from '@/components/base/Button.tsx'
import cls from '@/components/filters/FilterBar.module.css'

interface Props {
    children: ReactNode
    onClick: () => void
    variant?: 'primary' | 'secondary' | 'ghost'
    disabled?: boolean
}

export default function FilterButton({children, onClick, variant = 'secondary', disabled}: Props) {
    return (
        <Button variant={variant} className={cls.button} onClick={onClick} disabled={disabled} nopadding>
            {children}
        </Button>
    )
}
