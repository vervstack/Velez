import {useQuery} from '@tanstack/react-query';

import {FetchVolumes} from '@/processes/api/velez';

export const VOLUMES_QUERY_KEY = ['volumes'] as const;

export function useListVolumesQuery(includeUsage = false) {
    return useQuery({
        queryKey: [...VOLUMES_QUERY_KEY, includeUsage] as const,
        queryFn: () => FetchVolumes(includeUsage),
        staleTime: includeUsage ? 10 * 60_000 : 15_000,
        gcTime: 15 * 60_000,
        refetchOnWindowFocus: includeUsage ? false : undefined,
        retry: 1,
    });
}
