import { API_BASE_URL, REQUEST_TIMEOUT_MS } from '../config';
import { readSnapshot, writeSnapshot } from './cache';
import {
  ScoreboardParseError,
  parseScoreboard,
  type League,
  type Scoreboard,
  type ScoreboardSnapshot,
} from './types';

export type ApiErrorKind = 'network' | 'timeout' | 'http' | 'malformed' | 'aborted';

/** Error type whose `message` is always safe (and friendly) to show to people. */
export class ApiError extends Error {
  readonly kind: ApiErrorKind;
  readonly status?: number;

  constructor(kind: ApiErrorKind, message: string, status?: number) {
    super(message);
    this.name = 'ApiError';
    this.kind = kind;
    if (status !== undefined) {
      this.status = status;
    }
    Object.setPrototypeOf(this, new.target.prototype);
  }
}

const FRIENDLY = {
  network: "Can't reach the scoreboard service. Check your connection and try again.",
  timeout: 'The scoreboard service took too long to respond. Try again.',
  malformed: "The scoreboard service sent a response we couldn't read.",
  aborted: 'The request was cancelled.',
  httpFallback: (status: number) => `The scoreboard service returned an error (HTTP ${status}).`,
  httpWithMessage: (message: string) => `Couldn't load scores: ${message}`,
};

export interface FetchScoreboardParams {
  league: League;
  date: string;
  /** TanStack Query's abort signal; linked to the per-request timeout. */
  signal?: AbortSignal;
}

/** Absolute URL for one scoreboard day. */
export function scoreboardUrl(league: League, date: string): string {
  return `${API_BASE_URL}/v1/${league}/${date}`;
}

type RequestResult =
  | { kind: 'ok'; snapshot: ScoreboardSnapshot }
  | { kind: 'not-modified' };

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

async function readErrorMessage(response: Response): Promise<string | null> {
  try {
    const text = await response.text();
    if (!text) {
      return null;
    }
    const parsed: unknown = JSON.parse(text);
    if (isRecord(parsed) && typeof parsed.message === 'string' && parsed.message.trim() !== '') {
      return parsed.message.trim();
    }
    return null;
  } catch {
    return null;
  }
}

async function readEtag(response: Response): Promise<string> {
  try {
    return response.headers?.get('ETag') ?? response.headers?.get('etag') ?? '';
  } catch {
    return '';
  }
}

async function persistSnapshot(league: League, date: string, snapshot: ScoreboardSnapshot): Promise<void> {
  try {
    await writeSnapshot(league, date, snapshot);
  } catch {
    // Cache writes are best-effort: a full or unavailable disk must not break scores.
  }
}

/**
 * Performs one GET with a timeout that is linked to the caller's AbortSignal.
 * Resolves with either the parsed snapshot (and persists it) or a 304 marker.
 */
async function requestScoreboard(
  league: League,
  date: string,
  etag: string | null,
  signal?: AbortSignal,
): Promise<RequestResult> {
  if (signal?.aborted) {
    throw new ApiError('aborted', FRIENDLY.aborted);
  }

  const controller = new AbortController();
  let timedOut = false;
  const timer = setTimeout(() => {
    timedOut = true;
    controller.abort();
  }, REQUEST_TIMEOUT_MS);
  const onParentAbort = () => controller.abort();
  signal?.addEventListener('abort', onParentAbort, { once: true });

  const headers: Record<string, string> = { Accept: 'application/json' };
  if (etag) {
    headers['If-None-Match'] = etag;
  }

  try {
    let response: Response;
    try {
      response = await fetch(scoreboardUrl(league, date), {
        method: 'GET',
        headers,
        signal: controller.signal,
      });
    } catch (error) {
      if (timedOut) {
        throw new ApiError('timeout', FRIENDLY.timeout);
      }
      if (signal?.aborted || controller.signal.aborted) {
        throw new ApiError('aborted', FRIENDLY.aborted);
      }
      throw new ApiError('network', FRIENDLY.network);
    }

    if (timedOut) {
      throw new ApiError('timeout', FRIENDLY.timeout);
    }

    if (response.status === 304) {
      return { kind: 'not-modified' };
    }

    if (!response.ok) {
      const serverMessage = await readErrorMessage(response);
      throw new ApiError(
        'http',
        serverMessage ? FRIENDLY.httpWithMessage(serverMessage) : FRIENDLY.httpFallback(response.status),
        response.status,
      );
    }

    let json: unknown;
    try {
      json = JSON.parse(await response.text());
    } catch {
      throw new ApiError('malformed', FRIENDLY.malformed);
    }

    let board: Scoreboard;
    try {
      board = parseScoreboard(json);
    } catch (error) {
      if (error instanceof ScoreboardParseError) {
        throw new ApiError('malformed', FRIENDLY.malformed);
      }
      throw error;
    }

    if (board.league !== league || board.date !== date) {
      throw new ApiError('malformed', FRIENDLY.malformed);
    }

    const snapshot: ScoreboardSnapshot = {
      etag: await readEtag(response),
      board,
      savedAt: Date.now(),
    };
    await persistSnapshot(league, date, snapshot);
    return { kind: 'ok', snapshot };
  } finally {
    clearTimeout(timer);
    signal?.removeEventListener('abort', onParentAbort);
  }
}

/**
 * Fetches a scoreboard day with conditional-request support.
 *
 * 1. Reads the cached snapshot and sends `If-None-Match` when it has an ETag.
 * 2. 200: validates the payload, persists `{etag, board, savedAt}` and returns it.
 * 3. 304: reuses the cached board (if it is still readable) and bumps `savedAt`.
 * 4. 304 with no usable cached board: retries once without `If-None-Match`.
 */
export async function fetchScoreboard({ league, date, signal }: FetchScoreboardParams): Promise<ScoreboardSnapshot> {
  const cached = await readSnapshot(league, date);
  const first = await requestScoreboard(league, date, cached?.etag || null, signal);
  if (first.kind === 'ok') {
    return first.snapshot;
  }

  // 304 Not Modified: only trust a snapshot that is still present in storage.
  const confirmed = await readSnapshot(league, date);
  if (confirmed) {
    const refreshed: ScoreboardSnapshot = {
      etag: confirmed.etag,
      board: confirmed.board,
      savedAt: Date.now(),
    };
    await persistSnapshot(league, date, refreshed);
    return refreshed;
  }

  // 304 without a usable cached board: retry once, unconditionally.
  const retry = await requestScoreboard(league, date, null, signal);
  if (retry.kind === 'ok') {
    return retry.snapshot;
  }
  throw new ApiError('malformed', FRIENDLY.malformed);
}
