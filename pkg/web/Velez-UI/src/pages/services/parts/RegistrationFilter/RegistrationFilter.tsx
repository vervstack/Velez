import FilterSegmented from '@/components/filters/FilterSegmented.tsx'
import type {RegistrationFilter as Filter} from '@/pages/services/processes/partitionByRegistration.ts'

const OPTIONS = [
    {value: 'all', content: 'All'},
    {value: 'registered', content: 'Registered'},
    {value: 'unregistered', content: 'Not onboarded'},
]

interface Props {
    value: Filter
    onChange: (value: Filter) => void
}

export default function RegistrationFilter({value, onChange}: Props) {
    function handleChange(next: string) {
        onChange(next as Filter)
    }

    return <FilterSegmented options={OPTIONS} value={value} onChange={handleChange}/>
}
