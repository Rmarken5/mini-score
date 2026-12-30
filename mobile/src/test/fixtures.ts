import { API_BASE_URL } from '../config';
import type { Game, League, Scoreboard, ScoreboardSnapshot } from '../api/types';

export const TEST_DATE = '2026-12-30';

export function makeGame(overrides: Partial<Game> & { id: string }): Game {
  return {
    startTime: '2026-12-31T01:15:00Z',
    away: { abbr: 'BAL', score: 0 },
    home: { abbr: 'CIN', score: 0 },
    status: 'pre',
    detail: 'Thu, 8:15 PM',
    ...overrides,
  };
}

export function makeBoard(games: Game[], overrides: Partial<Scoreboard> = {}): Scoreboard {
  return {
    date: TEST_DATE,
    league: 'nfl',
    games,
    ...overrides,
  };
}

export function makeSnapshot(
  board: Scoreboard,
  overrides: Partial<ScoreboardSnapshot> = {},
): ScoreboardSnapshot {
  return {
    etag: '"etag-1"',
    board,
    savedAt: 1_700_000_000_000,
    ...overrides,
  };
}

export function scoreboardUrlFor(league: League, date: string): string {
  return `${API_BASE_URL}/v1/${league}/${date}`;
}

export interface MockResponseInit {
  status?: number;
  etag?: string;
}

/** Minimal Response stand-in: the client only uses status/ok/headers.get/text(). */
export function mockResponse(body: unknown, init: MockResponseInit = {}): Response {
  const status = init.status ?? 200;
  const text = typeof body === 'string' ? body : JSON.stringify(body);
  return {
    ok: status >= 200 && status < 300,
    status,
    headers: {
      get: (name: string) => {
        const lower = name.toLowerCase();
        if (lower === 'etag') {
          return init.etag ?? null;
        }
        if (lower === 'content-type') {
          return 'application/json';
        }
        return null;
      },
    },
    text: async () => text,
    json: async () => JSON.parse(text) as unknown,
  } as unknown as Response;
}

export function mockStatus(status: number, init: Omit<MockResponseInit, 'status'> = {}): Response {
  return mockResponse('', { status, ...init });
}

export interface AbortError extends Error {
  name: 'AbortError';
}

export function makeAbortError(): AbortError {
  const error = new Error('The operation was aborted.') as AbortError;
  error.name = 'AbortError';
  return error;
}

export function headersOf(init: RequestInit | undefined): Record<string, string> {
  const headers = init?.headers;
  if (!headers || Array.isArray(headers) || headers instanceof Headers) {
    return {};
  }
  return { ...headers };
}

export function urlOf(input: RequestInfo | URL): string {
  return typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url;
}
