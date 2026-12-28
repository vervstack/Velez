import {SegmentedControl, type SegmentedControlOption} from '@vervstack/chures'

import cls from '@/components/filters/FilterBar.module.css'

interface Props {
    options: SegmentedControlOption[]
    value: string
    onChange: (value: string) => void
    className?: string
}

export default function FilterSegmented({options, value, onChange, className}: Props) {
    return (
        <SegmentedControl
            options={options}
            value={value}
            onChange={onChange}
            className={className ?? cls.segmented}
        />
    )
}
