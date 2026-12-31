import AsyncStorage from '@react-native-async-storage/async-storage';

import { readSnapshot, scoreboardCacheKey, writeSnapshot } from '../cache';
import { ApiError, fetchScoreboard, scoreboardUrl } from '../client';
import { parseScoreboard } from '../types';
import { API_BASE_URL, REQUEST_TIMEOUT_MS } from '../../config';
import {
  TEST_DATE,
  headersOf,
  makeAbortError,
  makeBoard,
  makeGame,
  makeSnapshot,
  mockResponse,
  mockStatus,
} from '../../test/fixtures';

type FetchArgs = [input: RequestInfo | URL, init?: RequestInit];
type FetchMock = jest.Mock<Promise<Response>, FetchArgs>;

const originalFetch = globalThis.fetch;

let fetchMock: FetchMock;

const board = makeBoard([
  makeGame({
    id: '401772123',
    status: 'final',
    detail: 'Final',
    away: { abbr: 'BAL', score: 24 },
    home: { abbr: 'CIN', score: 27 },
  }),
]);

const freshBoard = makeBoard(
  [
    makeGame({
      id: '401772123',
      status: 'final',
      detail: 'Final',
      away: { abbr: 'BAL', score: 31 },
      home: { abbr: 'CIN', score: 27 },
    }),
  ],
  { date: '2026-12-31' },
);

async function waitForFetchCalls(count: number): Promise<void> {
  for (let i = 0; i < 100 && fetchMock.mock.calls.length < count; i += 1) {
    await Promise.resolve();
  }
  expect(fetchMock.mock.calls.length).toBeGreaterThanOrEqual(count);
}

function expectApiError(error: unknown, kind: ApiError['kind']): ApiError {
  expect(error).toBeInstanceOf(ApiError);
  const apiError = error as ApiError;
  expect(apiError.kind).toBe(kind);
  return apiError;
}

beforeEach(async () => {
  await AsyncStorage.clear();
  jest.clearAllMocks();
  fetchMock = jest.fn<Promise<Response>, FetchArgs>();
  globalThis.fetch = fetchMock as unknown as typeof fetch;
});

afterEach(() => {
  globalThis.fetch = originalFetch;
  jest.useRealTimers();
  jest.restoreAllMocks();
});

describe('scoreboardUrl', () => {
  it('builds league/date URLs under /v1', () => {
    expect(scoreboardUrl('nfl', '2026-12-30')).toBe(`${API_BASE_URL}/v1/nfl/2026-12-30`);
    expect(scoreboardUrl('mlb', '2026-07-04')).toBe(`${API_BASE_URL}/v1/mlb/2026-07-04`);
  });
});

describe('fetchScoreboard: 200 OK', () => {
  it('sends Accept: application/json, validates the payload, and persists {etag, board, savedAt}', async () => {
    fetchMock.mockResolvedValueOnce(mockResponse(board, { etag: '"v1-abc"' }));
    const before = Date.now();

    const snapshot = await fetchScoreboard({ league: 'nfl', date: TEST_DATE });

    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [url, init] = fetchMock.mock.calls[0] ?? [];
    expect(url).toBe(`${API_BASE_URL}/v1/nfl/${TEST_DATE}`);
    expect(init?.method).toBe('GET');
    expect(headersOf(init)).toEqual({ Accept: 'application/json' });
    expect(init?.signal).toBeInstanceOf(AbortSignal);

    expect(snapshot.etag).toBe('"v1-abc"');
    expect(snapshot.board).toEqual(board);
    expect(snapshot.savedAt).toBeGreaterThanOrEqual(before);
    expect(snapshot.savedAt).toBeLessThanOrEqual(Date.now());

    await expect(readSnapshot('nfl', TEST_DATE)).resolves.toEqual(snapshot);
  });

  it('normalises unexpected extra fields and stores an empty ETag when none is returned', async () => {
    fetchMock.mockResolvedValueOnce(
      mockResponse({
        date: TEST_DATE,
        league: 'nfl',
        extra: 'ignored',
        games: [
          {
            id: 'g1',
            startTime: '2026-12-31T01:15:00Z',
            away: { abbr: 'BAL', score: 0, extra: true },
            home: { abbr: 'CIN', score: 0 },
            status: 'pre',
            detail: 'Thu, 8:15 PM',
            venue: 'Paycor Stadium',
          },
        ],
      }),
    );

    const snapshot = await fetchScoreboard({ league: 'nfl', date: TEST_DATE });

    expect(snapshot.etag).toBe('');
    expect(Object.keys(snapshot.board).sort()).toEqual(['date', 'games', 'league']);
    expect(snapshot.board.games[0]).toEqual({
      id: 'g1',
      startTime: '2026-12-31T01:15:00Z',
      away: { abbr: 'BAL', score: 0 },
      home: { abbr: 'CIN', score: 0 },
      status: 'pre',
      detail: 'Thu, 8:15 PM',
    });
  });

  it('still returns scores when the cache write fails', async () => {
    jest.spyOn(AsyncStorage, 'setItem').mockRejectedValueOnce(new Error('disk full'));
    fetchMock.mockResolvedValueOnce(mockResponse(board, { etag: '"v1"' }));

    const snapshot = await fetchScoreboard({ league: 'nfl', date: TEST_DATE });

    expect(snapshot.board).toEqual(board);
    expect(snapshot.etag).toBe('"v1"');
  });
});

describe('fetchScoreboard: MLB inning line scores', () => {
  const baseGame = {
    id: 'mlb-1',
    startTime: '2026-07-04T17:05:00Z',
    away: { abbr: 'MIA', score: 0 },
    home: { abbr: 'PHI', score: 7 },
    status: 'final',
    detail: 'Final',
  };

  it('parses, normalises and persists innings while dropping unexpected fields', async () => {
    fetchMock.mockResolvedValueOnce(
      mockResponse(
        {
          date: TEST_DATE,
          league: 'mlb',
          extra: 'ignored',
          games: [
            {
              ...baseGame,
              venue: 'Citizens Bank Park',
              innings: {
                away: [0, 0, 0, 0, 0, 0, 0, 0, 0],
                home: [0, 1, 2, 0, 2, 0, 0, 2, 0],
                extra: 'ignored',
              },
            },
          ],
        },
        { etag: '"mlb-v1"' },
      ),
    );

    const snapshot = await fetchScoreboard({ league: 'mlb', date: TEST_DATE });

    expect(snapshot.board.games[0]).toEqual({
      ...baseGame,
      innings: {
        away: [0, 0, 0, 0, 0, 0, 0, 0, 0],
        home: [0, 1, 2, 0, 2, 0, 0, 2, 0],
      },
    });
    expect(Object.keys(snapshot.board.games[0] ?? {}).sort()).toEqual([
      'away',
      'detail',
      'home',
      'id',
      'innings',
      'startTime',
      'status',
    ]);
    expect(Object.keys(snapshot.board.games[0]?.innings ?? {}).sort()).toEqual(['away', 'home']);
    await expect(readSnapshot('mlb', TEST_DATE)).resolves.toEqual(snapshot);
  });

  it('persists extra-inning arrays up to 12 innings', async () => {
    const away = [0, 1, 0, 2, 0, 0, 0, 1, 0, 0, 1, 1];
    const home = [1, 0, 0, 0, 2, 0, 0, 0, 0, 0, 0, 2];
    fetchMock.mockResolvedValueOnce(
      mockResponse(
        { date: TEST_DATE, league: 'mlb', games: [{ ...baseGame, innings: { away, home } }] },
        { etag: '"mlb-v2"' },
      ),
    );

    const snapshot = await fetchScoreboard({ league: 'mlb', date: TEST_DATE });

    expect(snapshot.board.games[0]?.innings).toEqual({ away, home });
    await expect(readSnapshot('mlb', TEST_DATE)).resolves.toEqual(snapshot);
  });

  it('can omit innings for MLB games without inning data', async () => {
    fetchMock.mockResolvedValueOnce(
      mockResponse(
        { date: TEST_DATE, league: 'mlb', games: [baseGame] },
        { etag: '"mlb-v3"' },
      ),
    );

    const snapshot = await fetchScoreboard({ league: 'mlb', date: TEST_DATE });

    expect(snapshot.board.games[0]?.innings).toBeUndefined();
    expect('innings' in (snapshot.board.games[0] ?? {})).toBe(false);
    await expect(readSnapshot('mlb', TEST_DATE)).resolves.toEqual(snapshot);
  });

  it('does not fail the scoreboard when innings is malformed', async () => {
    fetchMock.mockResolvedValueOnce(
      mockResponse(
        {
          date: TEST_DATE,
          league: 'mlb',
          games: [
            { ...baseGame, id: 'bad-innings', innings: { away: [0, '1'], home: [0, 1] } },
          ],
        },
        { etag: '"mlb-v4"' },
      ),
    );

    const snapshot = await fetchScoreboard({ league: 'mlb', date: TEST_DATE });

    expect(snapshot.board.games[0]?.innings).toBeUndefined();
    expect(snapshot.board.games[0]?.home).toEqual({ abbr: 'PHI', score: 7 });
  });
});

describe('parseScoreboard: innings validation', () => {
  const baseGame = {
    id: 'mlb-1',
    startTime: '2026-07-04T17:05:00Z',
    away: { abbr: 'MIA', score: 0 },
    home: { abbr: 'PHI', score: 7 },
    status: 'final',
    detail: 'Final',
  };

  const parseWithInnings = (innings: unknown) =>
    parseScoreboard({
      date: TEST_DATE,
      league: 'mlb',
      games: [{ ...baseGame, innings, extra: 'ignored' }],
    }).games[0];

  it('returns fresh arrays and drops extra fields inside innings', () => {
    const away = [0, 0, 0, 0, 0, 0, 0, 0, 0];
    const home = [0, 1, 2, 0, 2, 0, 0, 2, 0];
    const game = parseWithInnings({ away, home, extra: 'ignored' });

    expect(game?.innings).toEqual({ away, home });
    expect(game?.innings?.away).not.toBe(away);
    expect(game?.innings?.home).not.toBe(home);
    expect(Object.keys(game?.innings ?? {}).sort()).toEqual(['away', 'home']);
    expect(game && 'extra' in game).toBe(false);
  });

  it('keeps differing array lengths as-is and does not enforce non-negative integers', () => {
    const game = parseWithInnings({ away: [1, 2, -1], home: [0, 1] });

    expect(game?.innings).toEqual({ away: [1, 2, -1], home: [0, 1] });
  });

  it('omits innings when the field is absent', () => {
    const game = parseScoreboard({
      date: TEST_DATE,
      league: 'mlb',
      games: [baseGame],
    }).games[0];

    expect(game?.innings).toBeUndefined();
    expect(game && 'innings' in game).toBe(false);
  });

  it.each([
    ['empty arrays', { away: [], home: [] }],
    ['an empty away array', { away: [], home: [0] }],
    ['an empty home array', { away: [0], home: [] }],
    ['a non-numeric element', { away: [0, '1'], home: [0, 1] }],
    ['a NaN element', { away: [0, Number.NaN], home: [0, 1] }],
    ['an infinite element', { away: [0, 1], home: [0, Number.POSITIVE_INFINITY] }],
    ['a null element', { away: [0, null], home: [0, 1] }],
    ['a missing home array', { away: [0, 1] }],
    ['a missing away array', { home: [0, 1] }],
    ['non-object values', [0, 1]],
    ['null', null],
    ['a string', '0,1'],
  ])('ignores malformed innings (%s) without failing the payload', (_label, innings) => {
    const game = parseWithInnings(innings);

    expect(game?.innings).toBeUndefined();
    expect(game && 'innings' in game).toBe(false);
    expect(game?.home).toEqual({ abbr: 'PHI', score: 7 });
  });
});

describe('fetchScoreboard: NFL quarter line scores', () => {
  const baseGame = {
    id: 'nfl-1',
    startTime: '2026-12-31T01:15:00Z',
    away: { abbr: 'BAL', score: 10 },
    home: { abbr: 'BUF', score: 36 },
    status: 'final',
    detail: 'Final',
  };

  it('parses, normalises and persists quarters while dropping unexpected fields', async () => {
    fetchMock.mockResolvedValueOnce(
      mockResponse(
        {
          date: TEST_DATE,
          league: 'nfl',
          extra: 'ignored',
          games: [
            {
              ...baseGame,
              venue: 'Highmark Stadium',
              quarters: {
                away: [7, 0, 3, 0],
                home: [10, 6, 7, 13],
                extra: 'ignored',
              },
            },
          ],
        },
        { etag: '"nfl-q1"' },
      ),
    );

    const snapshot = await fetchScoreboard({ league: 'nfl', date: TEST_DATE });

    expect(snapshot.board.games[0]).toEqual({
      ...baseGame,
      quarters: {
        away: [7, 0, 3, 0],
        home: [10, 6, 7, 13],
      },
    });
    expect(Object.keys(snapshot.board.games[0] ?? {}).sort()).toEqual([
      'away',
      'detail',
      'home',
      'id',
      'quarters',
      'startTime',
      'status',
    ]);
    expect(Object.keys(snapshot.board.games[0]?.quarters ?? {}).sort()).toEqual(['away', 'home']);
    expect('innings' in (snapshot.board.games[0] ?? {})).toBe(false);
    await expect(readSnapshot('nfl', TEST_DATE)).resolves.toEqual(snapshot);
  });

  it('persists overtime quarter arrays and differing lengths', async () => {
    const away = [7, 0, 3, 0, 6];
    const home = [0, 10, 0, 0];
    fetchMock.mockResolvedValueOnce(
      mockResponse(
        {
          date: TEST_DATE,
          league: 'nfl',
          games: [{ ...baseGame, quarters: { away, home } }],
        },
        { etag: '"nfl-q2"' },
      ),
    );

    const snapshot = await fetchScoreboard({ league: 'nfl', date: TEST_DATE });

    expect(snapshot.board.games[0]?.quarters).toEqual({ away, home });
    await expect(readSnapshot('nfl', TEST_DATE)).resolves.toEqual(snapshot);
  });

  it('can omit quarters for NFL games without quarter data', async () => {
    fetchMock.mockResolvedValueOnce(
      mockResponse(
        { date: TEST_DATE, league: 'nfl', games: [baseGame] },
        { etag: '"nfl-q3"' },
      ),
    );

    const snapshot = await fetchScoreboard({ league: 'nfl', date: TEST_DATE });

    expect(snapshot.board.games[0]?.quarters).toBeUndefined();
    expect('quarters' in (snapshot.board.games[0] ?? {})).toBe(false);
    await expect(readSnapshot('nfl', TEST_DATE)).resolves.toEqual(snapshot);
  });

  it('does not fail the scoreboard when quarters is malformed', async () => {
    fetchMock.mockResolvedValueOnce(
      mockResponse(
        {
          date: TEST_DATE,
          league: 'nfl',
          games: [
            { ...baseGame, id: 'bad-quarters', quarters: { away: [7, '0'], home: [10, 6] } },
          ],
        },
        { etag: '"nfl-q4"' },
      ),
    );

    const snapshot = await fetchScoreboard({ league: 'nfl', date: TEST_DATE });

    expect(snapshot.board.games[0]?.quarters).toBeUndefined();
    expect(snapshot.board.games[0]?.home).toEqual({ abbr: 'BUF', score: 36 });
  });
});

describe('parseScoreboard: quarters validation', () => {
  const baseGame = {
    id: 'nfl-1',
    startTime: '2026-12-31T01:15:00Z',
    away: { abbr: 'BAL', score: 10 },
    home: { abbr: 'BUF', score: 36 },
    status: 'final',
    detail: 'Final',
  };

  const parseWithQuarters = (quarters: unknown) =>
    parseScoreboard({
      date: TEST_DATE,
      league: 'nfl',
      games: [{ ...baseGame, quarters, extra: 'ignored' }],
    }).games[0];

  it('returns fresh arrays and drops extra fields inside quarters', () => {
    const away = [7, 0, 3, 0];
    const home = [10, 6, 7, 13];
    const game = parseWithQuarters({ away, home, extra: 'ignored' });

    expect(game?.quarters).toEqual({ away, home });
    expect(game?.quarters?.away).not.toBe(away);
    expect(game?.quarters?.home).not.toBe(home);
    expect(Object.keys(game?.quarters ?? {}).sort()).toEqual(['away', 'home']);
    expect(game && 'extra' in game).toBe(false);
    expect(game && 'innings' in game).toBe(false);
  });

  it('keeps differing array lengths as-is and does not enforce non-negative integers', () => {
    const game = parseWithQuarters({ away: [7, 0, -3], home: [10, 6] });

    expect(game?.quarters).toEqual({ away: [7, 0, -3], home: [10, 6] });
  });

  it('omits quarters when the field is absent', () => {
    const game = parseScoreboard({
      date: TEST_DATE,
      league: 'nfl',
      games: [baseGame],
    }).games[0];

    expect(game?.quarters).toBeUndefined();
    expect(game && 'quarters' in game).toBe(false);
  });

  it.each([
    ['empty arrays', { away: [], home: [] }],
    ['an empty away array', { away: [], home: [10] }],
    ['an empty home array', { away: [7], home: [] }],
    ['a non-numeric element', { away: [7, '0'], home: [10, 6] }],
    ['a NaN element', { away: [7, Number.NaN], home: [10, 6] }],
    ['an infinite element', { away: [7, 0], home: [10, Number.POSITIVE_INFINITY] }],
    ['a null element', { away: [7, null], home: [10, 6] }],
    ['a missing home array', { away: [7, 0] }],
    ['a missing away array', { home: [10, 6] }],
    ['non-object values', [7, 10]],
    ['null', null],
    ['a string', '7,10'],
  ])('ignores malformed quarters (%s) without failing the payload', (_label, quarters) => {
    const game = parseWithQuarters(quarters);

    expect(game?.quarters).toBeUndefined();
    expect(game && 'quarters' in game).toBe(false);
    expect(game?.home).toEqual({ abbr: 'BUF', score: 36 });
  });
});

describe('fetchScoreboard: conditional requests and 304', () => {
  it('sends If-None-Match from the cached snapshot and reuses the cached board on 304', async () => {
    const cached = makeSnapshot(board, { etag: '"v1-abc"', savedAt: 1_700_000_000_000 });
    await writeSnapshot('nfl', TEST_DATE, cached);
    fetchMock.mockResolvedValueOnce(mockStatus(304));
    jest.clearAllMocks();

    const snapshot = await fetchScoreboard({ league: 'nfl', date: TEST_DATE });

    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [, init] = fetchMock.mock.calls[0] ?? [];
    expect(headersOf(init)).toEqual({
      Accept: 'application/json',
      'If-None-Match': '"v1-abc"',
    });
    expect(snapshot.board).toEqual(board);
    expect(snapshot.etag).toBe('"v1-abc"');
    expect(snapshot.savedAt).toBeGreaterThan(cached.savedAt);
    // The confirmed snapshot (with the bumped savedAt) is persisted for next launch.
    await expect(readSnapshot('nfl', TEST_DATE)).resolves.toEqual(snapshot);
  });

  it('skips If-None-Match when the cached snapshot has no ETag', async () => {
    await writeSnapshot('nfl', TEST_DATE, makeSnapshot(board, { etag: '' }));
    fetchMock.mockResolvedValueOnce(mockResponse(board, { etag: '"v2"' }));

    const snapshot = await fetchScoreboard({ league: 'nfl', date: TEST_DATE });

    expect(headersOf(fetchMock.mock.calls[0]?.[1])).toEqual({ Accept: 'application/json' });
    expect(snapshot.etag).toBe('"v2"');
  });

  it('retries once without If-None-Match when a 304 arrives but no cached board is readable', async () => {
    const nextDate = '2026-12-31';
    const cached = makeSnapshot(makeBoard(board.games, { date: nextDate }), {
      etag: '"v1-abc"',
      savedAt: 5,
    });
    await AsyncStorage.setItem(scoreboardCacheKey('nfl', nextDate), JSON.stringify(cached));
    // First read (before the request) finds the snapshot so If-None-Match is sent;
    // the confirming read after the 304 finds nothing (e.g. cache cleared mid-flight).
    jest
      .spyOn(AsyncStorage, 'getItem')
      .mockResolvedValueOnce(JSON.stringify(cached))
      .mockResolvedValueOnce(null);
    fetchMock
      .mockResolvedValueOnce(mockStatus(304))
      .mockResolvedValueOnce(mockResponse(freshBoard, { etag: '"v2-def"' }));

    const snapshot = await fetchScoreboard({ league: 'nfl', date: nextDate });

    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(headersOf(fetchMock.mock.calls[0]?.[1])).toEqual({
      Accept: 'application/json',
      'If-None-Match': '"v1-abc"',
    });
    expect(headersOf(fetchMock.mock.calls[1]?.[1])).toEqual({ Accept: 'application/json' });
    expect(snapshot.etag).toBe('"v2-def"');
    expect(snapshot.board).toEqual(freshBoard);
    await expect(readSnapshot('nfl', nextDate)).resolves.toEqual(snapshot);
  });

  it('throws a friendly error when a 304 keeps arriving with no cached board', async () => {
    fetchMock.mockImplementation(async () => mockStatus(304));

    const error = await fetchScoreboard({ league: 'nfl', date: TEST_DATE }).catch((e: unknown) => e);
    const apiError = expectApiError(error, 'malformed');

    expect(apiError.message).toMatch(/couldn't read|unexpected/i);
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(headersOf(fetchMock.mock.calls[0]?.[1])).toEqual({ Accept: 'application/json' });
    expect(headersOf(fetchMock.mock.calls[1]?.[1])).toEqual({ Accept: 'application/json' });
  });
});

describe('fetchScoreboard: errors', () => {
  it('throws a friendly HTTP error including the server message', async () => {
    fetchMock.mockResolvedValueOnce(
      mockResponse({ message: 'Upstream scoreboard timed out' }, { status: 503 }),
    );

    const error = await fetchScoreboard({ league: 'nfl', date: TEST_DATE }).catch((e: unknown) => e);
    const apiError = expectApiError(error, 'http');

    expect(apiError.status).toBe(503);
    expect(apiError.message).toBe("Couldn't load scores: Upstream scoreboard timed out");
    await expect(readSnapshot('nfl', TEST_DATE)).resolves.toBeNull();
  });

  it('falls back to a status-based message when the error body is not JSON', async () => {
    fetchMock.mockResolvedValueOnce(mockResponse('<html>Bad Gateway</html>', { status: 502 }));

    const error = await fetchScoreboard({ league: 'nfl', date: TEST_DATE }).catch((e: unknown) => e);
    const apiError = expectApiError(error, 'http');

    expect(apiError.status).toBe(502);
    expect(apiError.message).toBe('The scoreboard service returned an error (HTTP 502).');
  });

  it('treats a non-JSON 200 body as malformed', async () => {
    fetchMock.mockResolvedValueOnce(mockResponse('<html>ok</html>', { status: 200 }));

    const error = await fetchScoreboard({ league: 'nfl', date: TEST_DATE }).catch((e: unknown) => e);
    const apiError = expectApiError(error, 'malformed');

    expect(apiError.message).toBe("The scoreboard service sent a response we couldn't read.");
  });

  it.each([
    ['games is not an array', { date: TEST_DATE, league: 'nfl', games: null }],
    ['a game is missing fields', { date: TEST_DATE, league: 'nfl', games: [{ id: '1' }] }],
    [
      'a game has an unknown status',
      { date: TEST_DATE, league: 'nfl', games: [{ ...board.games[0], status: 'overtime' }] },
    ],
    [
      'a score is a string',
      {
        date: TEST_DATE,
        league: 'nfl',
        games: [{ ...board.games[0], away: { abbr: 'BAL', score: '24' } }],
      },
    ],
    ['the league is unknown', { date: TEST_DATE, league: 'nba', games: [] }],
  ])('rejects a malformed payload when %s', async (_label, payload) => {
    fetchMock.mockResolvedValueOnce(mockResponse(payload));

    const error = await fetchScoreboard({ league: 'nfl', date: TEST_DATE }).catch((e: unknown) => e);
    expectApiError(error, 'malformed');
  });

  it('rejects a payload that echoes a different league or date', async () => {
    fetchMock.mockResolvedValueOnce(
      mockResponse({ ...board, league: 'mlb' }, { etag: '"v1"' }),
    );
    const wrongLeague = await fetchScoreboard({ league: 'nfl', date: TEST_DATE }).catch((e: unknown) => e);
    expectApiError(wrongLeague, 'malformed');

    fetchMock.mockResolvedValueOnce(
      mockResponse({ ...board, date: '2026-12-29' }, { etag: '"v1"' }),
    );
    const wrongDate = await fetchScoreboard({ league: 'nfl', date: TEST_DATE }).catch((e: unknown) => e);
    expectApiError(wrongDate, 'malformed');
    await expect(readSnapshot('nfl', TEST_DATE)).resolves.toBeNull();
  });

  it('wraps network failures in a friendly error', async () => {
    fetchMock.mockRejectedValueOnce(new TypeError('Network request failed'));

    const error = await fetchScoreboard({ league: 'nfl', date: TEST_DATE }).catch((e: unknown) => e);
    const apiError = expectApiError(error, 'network');

    expect(apiError.message).toBe(
      "Can't reach the scoreboard service. Check your connection and try again.",
    );
  });

  it('times out a hanging request and aborts the underlying signal', async () => {
    jest.useFakeTimers();
    let requestSignal: AbortSignal | undefined;
    fetchMock.mockImplementation((_input, init) => {
      requestSignal = init?.signal ?? undefined;
      return new Promise<Response>((_resolve, reject) => {
        init?.signal?.addEventListener('abort', () => reject(makeAbortError()));
      });
    });

    const outcome = fetchScoreboard({ league: 'nfl', date: TEST_DATE }).then(
      () => null,
      (e: unknown) => e,
    );
    await waitForFetchCalls(1);

    // Still waiting just before the timeout.
    await jest.advanceTimersByTimeAsync(REQUEST_TIMEOUT_MS - 1);
    expect(requestSignal?.aborted).toBe(false);

    await jest.advanceTimersByTimeAsync(1);
    const error = await outcome;
    const apiError = expectApiError(error, 'timeout');

    expect(apiError.message).toBe('The scoreboard service took too long to respond. Try again.');
    expect(requestSignal?.aborted).toBe(true);
    expect(jest.getTimerCount()).toBe(0);
  });

  it('aborts in flight when the TanStack abort signal fires and clears its timeout', async () => {
    jest.useFakeTimers();
    const controller = new AbortController();
    fetchMock.mockImplementation((_input, init) => {
      return new Promise<Response>((_resolve, reject) => {
        init?.signal?.addEventListener('abort', () => reject(makeAbortError()));
      });
    });

    const outcome = fetchScoreboard({
      league: 'nfl',
      date: TEST_DATE,
      signal: controller.signal,
    }).then(
      () => null,
      (e: unknown) => e,
    );
    await waitForFetchCalls(1);
    expect(jest.getTimerCount()).toBe(1);

    controller.abort();
    const error = await outcome;

    expectApiError(error, 'aborted');
    expect(jest.getTimerCount()).toBe(0);
  });

  it('does not start a request when the signal is already aborted', async () => {
    const controller = new AbortController();
    controller.abort();

    const error = await fetchScoreboard({
      league: 'nfl',
      date: TEST_DATE,
      signal: controller.signal,
    }).catch((e: unknown) => e);

    expectApiError(error, 'aborted');
    expect(fetchMock).not.toHaveBeenCalled();
  });
});
