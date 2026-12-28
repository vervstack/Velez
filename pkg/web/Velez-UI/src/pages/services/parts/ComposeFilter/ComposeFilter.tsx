import FilterSegmented from '@/components/filters/FilterSegmented.tsx'
import type {ComposeFilter as Filter} from '@/pages/services/processes/composeFilter.ts'

const OPTIONS = [
    {value: 'all', content: 'All'},
    {value: 'compose', content: 'Compose'},
    {value: 'nocompose', content: 'No compose'},
]

interface Props {
    value: Filter
    onChange: (value: Filter) => void
}

export default function ComposeFilter({value, onChange}: Props) {
    function handleChange(next: string) {
        onChange(next as Filter)
    }

    return <FilterSegmented options={OPTIONS} value={value} onChange={handleChange}/>
}
