import { QueryClient } from '@tanstack/react-query';

import { SCOREBOARD_GC_TIME_MS, STALE_TIME_MS } from './config';

/**
 * Shared TanStack Query configuration. Retries are off so failures surface as a
 * friendly error with an immediate Retry (and ETag-backed refreshes stay cheap).
 */
export function createQueryClient(): QueryClient {
  return new QueryClient({
    defaultOptions: {
      queries: {
        retry: false,
        staleTime: STALE_TIME_MS,
        gcTime: SCOREBOARD_GC_TIME_MS,
        refetchOnWindowFocus: true,
        refetchOnReconnect: true,
      },
    },
  });
}
