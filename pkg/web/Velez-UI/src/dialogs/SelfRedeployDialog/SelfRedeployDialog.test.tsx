import {fireEvent, render, screen, waitFor} from '@testing-library/react';
import {QueryClient, QueryClientProvider} from '@tanstack/react-query';
import {it, expect, vi} from 'vitest';

import SelfRedeployDialog from './SelfRedeployDialog';
import {SelfRedeployMutation} from '@/processes/queries/control_plane';
import {FetchImageVersionsForImage} from '@/processes/api/velez';

const mutateAsync = vi.fn();

vi.mock('@/processes/queries/control_plane', () => ({
    SelfRedeployMutation: vi.fn(() => ({mutateAsync, isPending: false})),
}));

vi.mock('@/processes/api/velez', async (importOriginal) => ({
    ...(await importOriginal<typeof import('@/processes/api/velez')>()),
    FetchImageVersionsForImage: vi.fn(async () => ({tags: ['latest', 'v0.2.9-rc']})),
}));

it('defaults to baked Velez image and tag and submits the full image reference', async () => {
    mutateAsync.mockResolvedValue({accepted: true});
    const qc = new QueryClient({defaultOptions: {queries: {retry: false}}});

    render(
        <QueryClientProvider client={qc}>
            <SelfRedeployDialog/>
        </QueryClientProvider>,
    );

    expect(screen.getByDisplayValue('vervstack/velez')).toBeInTheDocument();
    await waitFor(() => expect(vi.mocked(FetchImageVersionsForImage)).toHaveBeenCalledWith('vervstack/velez'));
    expect(SelfRedeployMutation).toHaveBeenCalled();

    fireEvent.click(screen.getByRole('button', {name: 'Redeploy'}));
    await waitFor(() => expect(mutateAsync).toHaveBeenCalledWith('vervstack/velez:latest'));
});
