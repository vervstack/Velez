import {fireEvent, render, screen} from '@testing-library/react';
import {beforeEach, it, expect, vi} from 'vitest';

import NodeResourcesGrid, {formatVolumeSize} from './NodeResourcesGrid';
import {useListContainersQuery} from '@/processes/queries/containers';
import {useListNetworksQuery} from '@/processes/queries/networks';
import {useListVolumesQuery} from '@/processes/queries/volumes';
import {useToaster} from '@/app/hooks/toaster/Toaster';

const navigateMock = vi.fn();

vi.mock('react-router-dom', () => ({
    useNavigate: () => navigateMock,
}));
vi.mock('@/processes/queries/containers', () => ({useListContainersQuery: vi.fn()}));
vi.mock('@/processes/queries/networks', () => ({useListNetworksQuery: vi.fn()}));
vi.mock('@/processes/queries/volumes', () => ({useListVolumesQuery: vi.fn()}));

beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(useListContainersQuery).mockReturnValue({data: {containers: [{}, {}, {}]}} as never);
    vi.mocked(useListNetworksQuery).mockReturnValue({data: {networks: [{}, {}]}} as never);
    vi.mocked(useListVolumesQuery).mockImplementation(((includeUsage: boolean) => ({
        data: includeUsage
            ? {totalSizeBytes: String(5 * 1024 ** 3)}
            : {volumes: [{name: 'a'}, {name: 'b'}, {name: 'c'}]},
    })) as never);
});

it('formats volume sizes in MB and GB', () => {
    expect(formatVolumeSize(0)).toBe('0 MB');
    expect(formatVolumeSize(10 * 1024 * 1024)).toBe('10 MB');
    expect(formatVolumeSize(1.5 * 1024 ** 3)).toBe('1.5 GB');
});

it('renders 2x2 counts and navigates services, containers and networks tiles', () => {
    render(<NodeResourcesGrid servicesCount={4}/>);

    expect(screen.getByRole('button', {name: /4\s*services/})).toBeInTheDocument();
    expect(screen.getByRole('button', {name: /3\s*containers/})).toBeInTheDocument();
    expect(screen.getByRole('button', {name: /2\s*networks/})).toBeInTheDocument();
    expect(screen.getByRole('button', {name: /3\s*volumes/})).toHaveTextContent('5.0 GB');

    fireEvent.click(screen.getByRole('button', {name: /4\s*services/}));
    expect(navigateMock).toHaveBeenCalledWith('/services');
    fireEvent.click(screen.getByRole('button', {name: /3\s*containers/}));
    expect(navigateMock).toHaveBeenCalledWith('/deployments');
    fireEvent.click(screen.getByRole('button', {name: /2\s*networks/}));
    expect(navigateMock).toHaveBeenCalledWith('/networks');
});

it('gives explicit feedback instead of navigating to a missing volumes route', () => {
    const bake = vi.fn();
    useToaster.setState({bake});

    render(<NodeResourcesGrid servicesCount={0}/>);

    fireEvent.click(screen.getByRole('button', {name: /volumes/}));
    expect(bake).toHaveBeenCalledTimes(1);
    expect(bake.mock.calls[0][0].title).toBe('Volumes');
    expect(navigateMock).not.toHaveBeenCalled();
});
