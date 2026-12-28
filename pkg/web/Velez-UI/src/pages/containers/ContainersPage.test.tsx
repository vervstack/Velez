import {describe, expect, it, vi} from 'vitest'
import {fireEvent, render, screen, within} from '@testing-library/react'
import {MemoryRouter} from 'react-router-dom'
import {QueryClient, QueryClientProvider} from '@tanstack/react-query'
import {ReactElement} from 'react'

import ContainersPage from '@/pages/containers/ContainersPage.tsx'
import type {LayoutEntry} from '@/pages/services/processes/groupContainers.ts'
import {containersOfEntry} from '@/pages/services/processes/partitionByRegistration.ts'

vi.mock('@/processes/queries/containers', () => ({
    useListContainersQuery: () => ({
        data: {
            containers: [
                {id: 'c1', name: 'pg-main', isRegistered: true},
                {id: 'c2', name: 'nginx-edge', isRegistered: false},
                {id: 'c3', name: 'shop-web', isRegistered: true, labels: {'com.docker.compose.project': 'shop'}},
                {id: 'c4', name: 'shop-db', isRegistered: true, labels: {'com.docker.compose.project': 'shop'}},
            ],
        },
        isLoading: false,
        error: null,
    }),
}))
vi.mock('@/pages/services/parts/ContainerSection/ContainerSection.tsx', () => ({
    default: ({title, entries}: {title: string; entries: LayoutEntry[]}) => {
        const count = entries.reduce((total, entry) => total + containersOfEntry(entry).length, 0)
        return (
            <section aria-label={title}>
                <span>{`${title} (${count})`}</span>
                <ul data-testid={`kinds-${title}`}>
                    {entries.map(entry => (
                        <li key={entry.kind === 'compose' ? entry.project : entry.kind}>{entry.kind}</li>
                    ))}
                </ul>
            </section>
        )
    },
}))

function renderPage(element: ReactElement) {
    const client = new QueryClient({defaultOptions: {queries: {retry: false}}})
    return render(<QueryClientProvider client={client}>{element}</QueryClientProvider>)
}

describe('ContainersPage', () => {
    it('orders compose groups first and filters by registration and compose segments', () => {
        renderPage(<MemoryRouter><ContainersPage/></MemoryRouter>)

        expect(screen.getByText('4 containers')).toBeInTheDocument()
        expect(screen.getByText('Registered (3)')).toBeInTheDocument()
        expect(screen.getByText('Not onboarded (1)')).toBeInTheDocument()
        const registeredKinds = within(screen.getByTestId('kinds-Registered')).getAllByRole('listitem')
        expect(registeredKinds.map(li => li.textContent)).toEqual(['compose', 'single'])

        fireEvent.click(screen.getByRole('radio', {name: 'Registered'}))
        expect(screen.queryByText('Not onboarded (1)')).not.toBeInTheDocument()
        expect(screen.getByText('3 containers')).toBeInTheDocument()

        fireEvent.click(screen.getAllByRole('radio', {name: 'All'})[0])
        fireEvent.click(screen.getByRole('radio', {name: 'Compose'}))
        expect(screen.getByText('2 containers')).toBeInTheDocument()
        expect(screen.queryByLabelText('Not onboarded')).not.toBeInTheDocument()
        const composeSectionKinds = within(screen.getByLabelText('Registered')).getAllByRole('listitem')
        expect(composeSectionKinds.map(li => li.textContent)).toEqual(['compose'])

        fireEvent.click(screen.getByRole('radio', {name: 'No compose'}))
        expect(screen.getByText('2 containers')).toBeInTheDocument()
        expect(screen.getByLabelText('Not onboarded')).toBeInTheDocument()
        const allItems = screen.getAllByRole('listitem').map(li => li.textContent)
        expect(allItems).not.toContain('compose')
    })
})
