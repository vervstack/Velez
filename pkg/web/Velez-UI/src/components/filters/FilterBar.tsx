import {ReactNode} from 'react'

import cls from '@/components/filters/FilterBar.module.css'

interface Props {
    children: ReactNode
    actions?: ReactNode
}

export default function FilterBar({children, actions}: Props) {
    return (
        <div className={cls.bar}>
            {children}
            {actions && <div className={cls.actions}>{actions}</div>}
        </div>
    )
}
