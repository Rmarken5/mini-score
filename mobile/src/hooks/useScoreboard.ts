import { useEffect, useMemo, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';

import { readSnapshot } from '../api/cache';
import { fetchScoreboard } from '../api/client';
import type { League, ScoreboardSnapshot } from '../api/types';
import { LIVE_POLL_INTERVAL_MS, STALE_TIME_MS } from '../config';
import { useAppActive } from './useAppActive';

export type ScoreboardQueryKey = readonly ['scoreboard', League, string];

/** Query key for one league/date. */
export function scoreboardQueryKey(league: League, date: string): ScoreboardQueryKey {
  return ['scoreboard', league, date] as const;
}

export function hasLiveGame(snapshot: ScoreboardSnapshot | null | undefined): boolean {
  return snapshot?.board.games.some((game) => game.status === 'live') ?? false;
}

/**
 * Poll every 30s only while a live game is on the board and the app is in the
 * foreground; otherwise no interval at all.
 */
export function liveRefetchInterval(
  snapshot: ScoreboardSnapshot | null | undefined,
  appActive: boolean,
): number | false {
  return appActive && hasLiveGame(snapshot) ? LIVE_POLL_INTERVAL_MS : false;
}

/**
 * Loads a scoreboard with cache-first hydration:
 *
 * - Immediately reads the AsyncStorage snapshot for the selected league/date
 *   and seeds the query cache (with the snapshot's real `savedAt` as its
 *   update time so a stale snapshot is conditionally refreshed right away).
 * - Only enables the query once hydration for that key has finished, so a
 *   cached snapshot renders without a loading flash and there is no request
 *   racing the hydration read.
 */
export function useScoreboard(league: League, date: string) {
  const queryClient = useQueryClient();
  const queryKey = useMemo(() => scoreboardQueryKey(league, date), [league, date]);
  const hydrationId = `${league}:${date}`;
  const [hydratedId, setHydratedId] = useState<string | null>(null);
  const appActive = useAppActive();

  useEffect(() => {
    let cancelled = false;

    const hydrate = async () => {
      try {
        const snapshot = await readSnapshot(league, date);
        if (cancelled) {
          return;
        }
        if (snapshot) {
          const existing = queryClient.getQueryData<ScoreboardSnapshot>(queryKey);
          if (!existing || existing.savedAt < snapshot.savedAt) {
            // Keep the snapshot's real age so staleTime/refetch-on-mount behave
            // as if the data had been fetched at `savedAt`.
            queryClient.setQueryData<ScoreboardSnapshot>(queryKey, snapshot, {
              updatedAt: snapshot.savedAt,
            });
          }
        }
      } catch {
        // readSnapshot never throws on storage errors; anything else just means
        // "no cache" and the query falls back to a normal loading state.
      } finally {
        if (!cancelled) {
          setHydratedId(hydrationId);
        }
      }
    };

    void hydrate();

    return () => {
      cancelled = true;
    };
  }, [league, date, hydrationId, queryClient, queryKey]);

  // A key that already has data in the in-memory query cache (e.g. switching
  // back to a tab/date visited moments ago) is usable before its storage
  // hydration finishes, so switching never flashes the skeleton.
  const hasInMemoryData = queryClient.getQueryData<ScoreboardSnapshot>(queryKey) !== undefined;
  const isHydrated = hydratedId === hydrationId || hasInMemoryData;

  const query = useQuery<ScoreboardSnapshot, Error>({
    queryKey,
    queryFn: ({ signal }) => fetchScoreboard({ league, date, signal }),
    enabled: isHydrated,
    staleTime: STALE_TIME_MS,
    refetchInterval: (currentQuery) => liveRefetchInterval(currentQuery.state.data, appActive),
    refetchIntervalInBackground: false,
  });

  return {
    ...query,
    snapshot: query.data,
    board: query.data?.board,
    savedAt: query.data?.savedAt ?? null,
    isHydrated,
  };
}
