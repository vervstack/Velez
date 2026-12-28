import {describe, expect, it, vi} from 'vitest'
import {render, screen} from '@testing-library/react'
import {MemoryRouter} from 'react-router-dom'

import ResourcesSection from '@/widgets/service/ResourcesSection/ResourcesSection.tsx'

vi.mock('@/processes/queries/containers.ts', () => ({
    serviceContainerFilter: () => [{field: 'service'}],
    useListContainersQuery: (filters?: unknown[]) => ({data: {containers: filters
        ? [{id: 'root', name: 'app', imageName: 'app:1'}]
        : [{id: 'root', status: 'running'}, {id: 'side', status: 'exited', networkOwnerContainerId: 'root'}, {id: 'other'}]}}),
}))
vi.mock('@/processes/queries/services', () => ({
    useGetServiceResourcesQuery: () => ({data: []}),
    useGetVervonomiconQuery: () => ({data: undefined}),
    useGetServiceAboutQuery: () => ({data: {sidecars: [
        {containerId: 'side', name: 'proxy', imageName: 'proxy:1'},
        {containerId: 'other', name: 'ui', imageName: 'ui:1'},
    ]}}),
    useGetServiceGraphQuery: () => ({data: {outgoing: [
        {id: 'db', kind: 'service'}, {id: 'external', kind: 'resource'},
    ]}}),
}))

describe('ResourcesSection', () => {
    it('shows containers, marks shared networks and links service dependencies', () => {
        render(<MemoryRouter><ResourcesSection serviceName="app"/></MemoryRouter>)
        expect(screen.getByRole('link', {name: /app.*app:1/}).getAttribute('href')).toBe('/container/root')
        expect(screen.getByRole('link', {name: /proxy host.*proxy:1/}).getAttribute('href')).toBe('/container/side')
        expect(screen.getByRole('link', {name: /ui.*ui:1/}).textContent).not.toContain('host')
        expect(screen.getByRole('link', {name: /db.*Service/}).getAttribute('href')).toBe('/service/db')
        expect(screen.queryByText('external')).toBeNull()
        expect(document.querySelector('[data-tooltip-content="exited"]')).not.toBeNull()
    })
})
