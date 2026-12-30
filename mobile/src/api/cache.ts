import AsyncStorage from '@react-native-async-storage/async-storage';

import { parseScoreboard, type League, type ScoreboardSnapshot } from './types';

const CACHE_PREFIX = 'miniscore:scoreboard:v1';

/** AsyncStorage key for one league/date snapshot. */
export function scoreboardCacheKey(league: League, date: string): string {
  return `${CACHE_PREFIX}:${league}:${date}`;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

/**
 * Reads and validates the cached snapshot for a league/date.
 * Storage failures, corrupt JSON and malformed snapshots all resolve to null so
 * a bad cache entry can never block a fresh network request.
 */
export async function readSnapshot(league: League, date: string): Promise<ScoreboardSnapshot | null> {
  try {
    const raw = await AsyncStorage.getItem(scoreboardCacheKey(league, date));
    if (!raw) {
      return null;
    }
    const parsed: unknown = JSON.parse(raw);
    if (!isRecord(parsed)) {
      return null;
    }
    const { etag, savedAt, board } = parsed;
    if (typeof etag !== 'string' || typeof savedAt !== 'number' || !Number.isFinite(savedAt)) {
      return null;
    }
    const validated = parseScoreboard(board);
    if (validated.league !== league || validated.date !== date) {
      return null;
    }
    return { etag, board: validated, savedAt };
  } catch {
    return null;
  }
}

/** Persists a snapshot. Callers that can tolerate storage failures should catch. */
export async function writeSnapshot(
  league: League,
  date: string,
  snapshot: ScoreboardSnapshot,
): Promise<void> {
  await AsyncStorage.setItem(scoreboardCacheKey(league, date), JSON.stringify(snapshot));
}

/** Removes the cached snapshot for one league/date. */
export async function clearSnapshot(league: League, date: string): Promise<void> {
  await AsyncStorage.removeItem(scoreboardCacheKey(league, date));
}
