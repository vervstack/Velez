import {render, screen, waitFor} from '@testing-library/react';
import {QueryClient, QueryClientProvider} from '@tanstack/react-query';
import {it, expect, vi} from 'vitest';

import ImageTagPicker, {imageRepositoryOf, orderImageTags} from './ImageTagPicker';
import {FetchImageVersionsForImage} from '@/processes/api/velez';

vi.mock('@/processes/api/velez', async (importOriginal) => ({
    ...(await importOriginal<typeof import('@/processes/api/velez')>()),
    FetchImageVersionsForImage: vi.fn(),
}));

it('extracts repository without tag or digest and keeps registry port', () => {
    expect(imageRepositoryOf(' vervstack/velez ')).toBe('vervstack/velez');
    expect(imageRepositoryOf('vervstack/velez:v0.2.9')).toBe('vervstack/velez');
    expect(imageRepositoryOf('localhost:5000/team/velez:1.0')).toBe('localhost:5000/team/velez');
    expect(imageRepositoryOf('ghcr.io/org/img@sha256:abcd')).toBe('ghcr.io/org/img');
});

it('puts latest tag first when present', () => {
    expect(orderImageTags(['v1', 'latest', 'v2'])).toEqual(['latest', 'v1', 'v2']);
    expect(orderImageTags(['v1', 'v2'])).toEqual(['v1', 'v2']);
});

it('loads tags for the exact image repository only', async () => {
    vi.mocked(FetchImageVersionsForImage).mockResolvedValue({tags: ['latest', 'v1']} as never);
    const qc = new QueryClient({defaultOptions: {queries: {retry: false}}});

    render(
        <QueryClientProvider client={qc}>
            <ImageTagPicker image="vervstack/velez" tag="latest"
                            onImageChange={vi.fn()} onTagChange={vi.fn()}/>
        </QueryClientProvider>,
    );

    await waitFor(() => expect(FetchImageVersionsForImage).toHaveBeenCalledWith('vervstack/velez'));
    await waitFor(() => expect(vi.mocked(FetchImageVersionsForImage).mock.calls[0][0]).toBe('vervstack/velez'));
    expect(screen.getByDisplayValue('vervstack/velez')).toBeInTheDocument();
});
