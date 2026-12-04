import {ChangeEvent, ReactNode, useId, useState} from 'react'
import cls from './CollapsibleListSection.module.css'

interface Props<T> {
    title: string
    subtitle?: string
    items: readonly T[]
    searchableText: (item: T) => string
    renderItem: (item: T, index: number, visible: readonly T[]) => ReactNode
    renderList?: (items: ReactNode) => ReactNode
    emptyMessage?: string
}

export default function CollapsibleListSection<T>({title, subtitle, items, searchableText, renderItem, renderList, emptyMessage = 'No items found.'}: Props<T>) {
    const [isExpanded, setIsExpanded] = useState(true)
    const [search, setSearch] = useState('')
    const [visibleCount, setVisibleCount] = useState(10)
    const contentId = useId()
    const filtered = items.filter(item => searchableText(item).toLowerCase().includes(search.toLowerCase()))
    const visible = filtered.slice(0, visibleCount)
    const rows = visible.map((item, index) => renderItem(item, index, visible))

    function handleSearch(event: ChangeEvent<HTMLInputElement>) {
        setSearch(event.target.value)
        setVisibleCount(10)
    }

    return <section className={cls.Section}>
        <button type="button" className={cls.Header} aria-expanded={isExpanded} aria-controls={contentId} onClick={() => setIsExpanded(!isExpanded)}>
            <span>{title}</span><span aria-hidden="true">{isExpanded ? '▾' : '▸'}</span>
        </button>
        {subtitle && <p className={cls.Subtitle}>{subtitle}</p>}
        {isExpanded && <div id={contentId} className={cls.Content}>
            <input className={cls.Search} type="search" aria-label={`Search ${title}`} placeholder={`Search ${title}`} value={search} onChange={handleSearch}/>
            {filtered.length === 0 ? <p className={cls.Empty}>{search ? 'No matching items.' : emptyMessage}</p> : (renderList ? renderList(rows) : rows)}
            {visible.length < filtered.length && <button type="button" className={cls.More} onClick={() => setVisibleCount(visibleCount + 10)}>
                Show more ({visible.length} of {filtered.length})
            </button>}
        </div>}
    </section>
}
