import {describe, expect, it, vi} from 'vitest'
import {render, screen, within} from '@testing-library/react'

import ServiceHero from '@/widgets/service/ServiceHero/ServiceHero.tsx'
import {useGetServiceMetricsQuery} from '@/processes/queries/services'

vi.mock('@/processes/queries/services', () => ({
    useGetServiceAboutQuery: () => ({data: {}}),
    useGetServiceMetricsQuery: vi.fn(),
}))
vi.mock('@/processes/queries/vcn.ts', () => ({useListVcnNetworksQuery: () => ({data: []})}))

type MetricsQuery = ReturnType<typeof useGetServiceMetricsQuery>

function renderHero(cpu?: number) {
    vi.mocked(useGetServiceMetricsQuery).mockReturnValue({
        data: {replicas: '1 / 1', replicasDesired: 1, uptime: '', cpu, mem: 0, memMax: 0},
    } as Partial<MetricsQuery> as MetricsQuery)
    render(<ServiceHero serviceName="app"/>)
    const tile = screen.getByText('CPU').parentElement
    if (!tile) throw new Error('CPU tile missing')
    return within(tile)
}

describe('ServiceHero', () => {
    it('shows zero CPU when measured', () => {
        expect(renderHero(0).getByText('0.0%')).toBeTruthy()
    })

    it('shows a dash when CPU is unavailable', () => {
        expect(renderHero().getByText('—')).toBeTruthy()
    })
})
