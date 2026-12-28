import {beforeEach, describe, expect, it, vi} from 'vitest'
import {fireEvent, render, screen} from '@testing-library/react'
import {MemoryRouter} from 'react-router-dom'
import {QueryClient, QueryClientProvider} from '@tanstack/react-query'
import {ReactElement} from 'react'

import ServicesPage from '@/pages/services/ServicesPage.tsx'
import {useListServicesQuery} from '@/processes/queries/services'

vi.mock('@/processes/queries/services', () => ({
    SERVICES_QUERY_KEY: ['services'],
    useListServicesQuery: vi.fn(),
}))
vi.mock('@/processes/queries/vcn.ts', () => ({useListVcnNetworksQuery: () => ({data: []})}))
vi.mock('@/processes/queries/smerds', () => ({useListSmerdsQuery: () => ({data: {smerds: []}})}))
vi.mock('@/widgets/AvailableOnboardings/AvailableOnboardings.tsx', () => ({
    default: ({search}: {search?: string}) => <span data-testid="onboardings" data-search={search}/>,
}))
vi.mock('@/pages/services/parts/PendingWebServerAdoptions/PendingWebServerAdoptions.tsx', () => ({default: () => null}))
vi.mock('@/components/services/ServiceCard', () => ({
    default: ({service}: {service: {name: string}}) => <span>{service.name}</span>,
}))

function mockServices(services: Array<{name: string}>) {
    vi.mocked(useListServicesQuery).mockImplementation(() => ({
        data: {services: services.map(s => ({...s, displayName: s.name}))},
        isLoading: false,
        error: null,
    }) as unknown as ReturnType<typeof useListServicesQuery>)
}

function renderPage(element: ReactElement) {
    const client = new QueryClient({defaultOptions: {queries: {retry: false}}})
    return render(<QueryClientProvider client={client}>{element}</QueryClientProvider>)
}

describe('ServicesPage', () => {
    beforeEach(() => {
        localStorage.clear()
        vi.clearAllMocks()
        mockServices([])
    })

    it('hides top-right Create service when empty and keeps center CTA', () => {
        renderPage(<MemoryRouter><ServicesPage/></MemoryRouter>)

        expect(screen.queryByRole('button', {name: 'Create service'})).not.toBeInTheDocument()
        expect(screen.getByRole('button', {name: 'Create your first service'})).toBeInTheDocument()
        expect(screen.queryByText('Show VervStack Services')).not.toBeInTheDocument()
        expect(screen.queryByText('Show all containers')).not.toBeInTheDocument()
    })

    it('shows top-right Create service when services exist and toggles scope via segments', () => {
        mockServices([{name: 'alpha'}])
        renderPage(<MemoryRouter><ServicesPage/></MemoryRouter>)

        expect(screen.getByRole('button', {name: 'Create service'})).toBeInTheDocument()
        expect(screen.getByText('alpha')).toBeInTheDocument()

        fireEvent.click(screen.getByRole('radio', {name: 'All + VervStack'}))
        expect(useListServicesQuery).toHaveBeenLastCalledWith(true)
        expect(localStorage.getItem('services.includeInternal')).toBe('true')
    })

    it('passes search text down to available onboardings', () => {
        mockServices([{name: 'alpha'}])
        renderPage(<MemoryRouter><ServicesPage/></MemoryRouter>)

        fireEvent.change(screen.getByRole('textbox', {name: 'Filter services'}), {target: {value: 'postg'}})
        expect(screen.getByTestId('onboardings')).toHaveAttribute('data-search', 'postg')
    })
})
