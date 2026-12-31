import { Platform } from 'react-native';

/**
 * App-wide configuration. Values that must be known at bundle time live here.
 *
 * `EXPO_PUBLIC_*` values are inlined by Metro at build time; see `.env.example`.
 */
export const DEFAULT_API_BASE_URL = 'https://mini-score-1029850161653.us-east4.run.app';

/** Public Mini Score website (custom domain mapped to the same service). */
export const DEFAULT_WEBSITE_URL = 'https://mini-score.markenshop.dev';

/** Normalises a configured base URL (trims whitespace and trailing slashes). */
export function resolveApiBaseUrl(raw: string | undefined): string {
  const trimmed = raw?.trim();
  if (!trimmed) {
    return DEFAULT_API_BASE_URL;
  }
  return trimmed.replace(/\/+$/, '');
}

/** Normalises an optional http(s) URL; empty or non-http values become ''. */
export function resolveOptionalUrl(raw: string | undefined): string {
  const trimmed = raw?.trim();
  if (!trimmed || !/^https?:\/\/\S+$/i.test(trimmed)) {
    return '';
  }
  return trimmed.replace(/\/+$/, '');
}

export const API_BASE_URL = resolveApiBaseUrl(process.env.EXPO_PUBLIC_API_BASE_URL);

/** Public scoreboard website linked from the app footer (defaults to the Mini Score domain). */
export function resolveWebsiteUrl(raw: string | undefined): string {
  return resolveOptionalUrl(raw) || DEFAULT_WEBSITE_URL;
}

export const WEBSITE_URL = resolveWebsiteUrl(process.env.EXPO_PUBLIC_WEBSITE_URL);

/** Public Ko-fi tip page opened by the footer's "♥ Tip the developer" button. */
export const DEFAULT_TIP_URL = 'https://ko-fi.com/markenshop';

/**
 * Resolves the creator tip page. iOS is deliberately left without the button
 * (Apple requires in-app purchase for tips outside the US storefront), so the
 * result is always '' there. Android and web fall back to the Ko-fi page and
 * accept an https override via EXPO_PUBLIC_TIP_URL.
 *
 * On Google Play, a direct tip where 100% goes to the creator and the payer
 * receives no digital content or service is treated as a peer-to-peer payment,
 * so an external Ko-fi page is allowed.
 */
export function resolveTipUrl(raw: string | undefined, platform: string = Platform.OS): string {
  if (platform === 'ios') {
    return '';
  }
  return resolveOptionalUrl(raw) || DEFAULT_TIP_URL;
}

export const TIP_URL = resolveTipUrl(process.env.EXPO_PUBLIC_TIP_URL);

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
