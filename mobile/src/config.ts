/**
 * App-wide configuration. Values that must be known at bundle time live here.
 *
 * `EXPO_PUBLIC_API_BASE_URL` is inlined by Metro at build time; see `.env.example`.
 */
export const DEFAULT_API_BASE_URL = 'https://mini-score-1029850161653.us-east4.run.app';

/** Normalises a configured base URL (trims whitespace and trailing slashes). */
export function resolveApiBaseUrl(raw: string | undefined): string {
  const trimmed = raw?.trim();
  if (!trimmed) {
    return DEFAULT_API_BASE_URL;
  }
  return trimmed.replace(/\/+$/, '');
}

export const API_BASE_URL = resolveApiBaseUrl(process.env.EXPO_PUBLIC_API_BASE_URL);

/** North American sports dates are anchored to the Eastern time zone. */
export const SCOREBOARD_TIME_ZONE = 'America/New_York';

/** Abort a scoreboard request after this long. */
export const REQUEST_TIMEOUT_MS = 10_000;

/** Consider a scoreboard snapshot stale after this long. */
export const STALE_TIME_MS = 15_000;

/** Poll while the current board has a live game. */
export const LIVE_POLL_INTERVAL_MS = 30_000;

/** Tick the "Updated Xs ago" label at this cadence. */
export const CLOCK_TICK_MS = 15_000;

/** Keep in-memory snapshots around for fast tab/date switches. */
export const SCOREBOARD_GC_TIME_MS = 30 * 60_000;

/** Number of days before and after today shown in the date strip. */
export const DATE_STRIP_DAYS_BEFORE = 7;
export const DATE_STRIP_DAYS_AFTER = 7;
