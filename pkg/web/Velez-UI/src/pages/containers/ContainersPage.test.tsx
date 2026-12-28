import {describe, expect, it, vi} from 'vitest'
import {fireEvent, render, screen} from '@testing-library/react'
import {MemoryRouter} from 'react-router-dom'
import {QueryClient, QueryClientProvider} from '@tanstack/react-query'
import {ReactElement} from 'react'

import ContainersPage from '@/pages/containers/ContainersPage.tsx'
import type {LayoutEntry} from '@/pages/services/processes/groupContainers.ts'

vi.mock('@/processes/queries/containers', () => ({
    useListContainersQuery: () => ({
        data: {
            containers: [
                {id: 'c1', name: 'pg-main', isRegistered: true},
                {id: 'c2', name: 'nginx-edge', isRegistered: false},
            ],
        },
        isLoading: false,
        error: null,
    }),
}))
vi.mock('@/pages/services/parts/ContainerSection/ContainerSection.tsx', () => ({
    default: ({title, entries}: {title: string; entries: LayoutEntry[]}) => (
        <section aria-label={title}>{title} ({entries.length})</section>
    ),
}))

function renderPage(element: ReactElement) {
    const client = new QueryClient({defaultOptions: {queries: {retry: false}}})
    return render(<QueryClientProvider client={client}>{element}</QueryClientProvider>)
}

describe('ContainersPage', () => {
    it('renders container sections without toggles and filters by registration segment', () => {
        renderPage(<MemoryRouter><ContainersPage/></MemoryRouter>)

        expect(screen.getByText('2 containers')).toBeInTheDocument()
        expect(screen.getByText('Registered (1)')).toBeInTheDocument()
        expect(screen.getByText('Not onboarded (1)')).toBeInTheDocument()
        expect(screen.queryByText('Show VervStack Services')).not.toBeInTheDocument()
        expect(screen.queryByText('Show all containers')).not.toBeInTheDocument()

        fireEvent.click(screen.getByRole('radio', {name: 'Registered'}))

        expect(screen.queryByText('Not onboarded (1)')).not.toBeInTheDocument()
        expect(screen.getByText('Registered (1)')).toBeInTheDocument()
        expect(screen.getByText('1 containers')).toBeInTheDocument()
    })
})
