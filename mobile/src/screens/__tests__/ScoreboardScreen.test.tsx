import AsyncStorage from '@react-native-async-storage/async-storage';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react-native';
import { AppState, Linking, type AppStateStatus } from 'react-native';
import { SafeAreaProvider, type Metrics } from 'react-native-safe-area-context';

import { writeSnapshot } from '../../api/cache';
import { DEFAULT_WEBSITE_URL, TIP_URL } from '../../config';
import {
  addDays,
  addMonths,
  buildDateStrip,
  formatLongDate,
  formatMediumDate,
  formatMonthYear,
  parseDateKey,
  todayInTimeZone,
} from '../../lib/dates';
import { createQueryClient } from '../../queryClient';
import { ScoreboardScreen } from '../ScoreboardScreen';
import {
  headersOf,
  makeAbortError,
  makeBoard,
  makeGame,
  makeSnapshot,
  mockResponse,
  mockStatus,
  scoreboardUrlFor,
  urlOf,
} from '../../test/fixtures';

type FetchArgs = [input: RequestInfo | URL, init?: RequestInit];
type RouteHandler = (url: string, init?: RequestInit) => Response | Promise<Response>;

const originalFetch = globalThis.fetch;

const METRICS: Metrics = {
  frame: { x: 0, y: 0, width: 390, height: 844 },
  insets: { top: 47, left: 0, right: 0, bottom: 34 },
};

// "Today" is whatever America/New_York says when the suite starts; the screen
// computes the same value when it mounts.
const today = todayInTimeZone(new Date());
const tomorrow = addDays(today, 1);
const days = buildDateStrip(today);
const todayLabel = days[7]?.accessibilityLabel ?? '';
const tomorrowDay = days[8];
// Well outside the ±7-day strip, so it can only be reached through the calendar.
const target = addDays(today, 40);
const targetDayAfter = addDays(target, 1);

const nflFinal = makeGame({
  id: 'nfl-final',
  status: 'final',
  detail: 'Final',
  away: { abbr: 'BAL', score: 24 },
  home: { abbr: 'CIN', score: 27 },
});
const nflUpdatedFinal = makeGame({
  id: 'nfl-final',
  status: 'final',
  detail: 'Final',
  away: { abbr: 'BAL', score: 31 },
  home: { abbr: 'CIN', score: 27 },
});
const nflLive = makeGame({
  id: 'nfl-live',
  status: 'live',
  detail: 'Q3 8:15',
  away: { abbr: 'KC', score: 10 },
  home: { abbr: 'BUF', score: 14 },
});
const nflLiveFinal = makeGame({
  id: 'nfl-live',
  status: 'final',
  detail: 'Final',
  away: { abbr: 'KC', score: 10 },
  home: { abbr: 'BUF', score: 14 },
});
const nflPre = makeGame({
  id: 'nfl-pre',
  status: 'pre',
  detail: '8:20 PM',
  away: { abbr: 'SEA', score: 0 },
  home: { abbr: 'LAR', score: 0 },
});
const tomorrowFinal = makeGame({
  id: 'nfl-tomorrow',
  status: 'final',
  detail: 'Final',
  away: { abbr: 'NYJ', score: 7 },
  home: { abbr: 'NE', score: 10 },
});
const nflWithQuarters = makeGame({
  id: 'nfl-quarters',
  status: 'final',
  detail: 'Final',
  away: { abbr: 'BAL', score: 10 },
  home: { abbr: 'BUF', score: 36 },
  quarters: {
    away: [7, 0, 3, 0],
    home: [10, 6, 7, 13],
  },
});
const mlbFinal = makeGame({
  id: 'mlb-final',
  status: 'final',
  detail: 'Final',
  away: { abbr: 'NYY', score: 3 },
  home: { abbr: 'BOS', score: 5 },
});
const mlbWithInnings = makeGame({
  id: 'mlb-innings',
  status: 'final',
  detail: 'Final',
  away: { abbr: 'MIA', score: 0 },
  home: { abbr: 'PHI', score: 7 },
  innings: {
    away: [0, 0, 0, 0, 0, 0, 0, 0, 0],
    home: [0, 1, 2, 0, 2, 0, 0, 2, 0],
  },
});
const targetGame = makeGame({
  id: 'nfl-target',
  status: 'final',
  detail: 'Final',
  away: { abbr: 'GB', score: 21 },
  home: { abbr: 'DET', score: 24 },
});
const targetNextGame = makeGame({
  id: 'nfl-target-next',
  status: 'final',
  detail: 'Final',
  away: { abbr: 'CHI', score: 17 },
  home: { abbr: 'MIN', score: 20 },
});

const todayBoard = makeBoard([nflFinal, nflLive, nflPre], { date: today });
const nflQuartersBoard = makeBoard([nflWithQuarters], { date: today });
const mlbTodayBoard = makeBoard([mlbFinal], { date: today, league: 'mlb' });
const mlbInningsBoard = makeBoard([mlbWithInnings], { date: today, league: 'mlb' });
const tomorrowBoard = makeBoard([tomorrowFinal], { date: tomorrow });
const targetBoard = makeBoard([targetGame], { date: target });
const targetNextBoard = makeBoard([targetNextGame], { date: targetDayAfter });

/** "December 2026" for a date key, optionally shifted by whole months. */
function monthLabelFor(dateKey: string, delta = 0): string {
  const civil = parseDateKey(dateKey);
  if (!civil) {
    throw new Error(`Invalid date key: ${dateKey}`);
  }
  const cursor = addMonths(civil.year, civil.month, delta);
  return formatMonthYear(cursor.year, cursor.month);
}

/** Opens the calendar from the date button and pages forward to `targetKey`. */
async function pickDateInCalendar(targetKey: string): Promise<void> {
  await fireEvent.press(screen.getByTestId('open-date-picker'));
  expect(screen.getByTestId('calendar-month-label')).toBeOnTheScreen();
  for (let step = 0; step < 24 && !screen.queryByTestId(`calendar-day-${targetKey}`); step += 1) {
    await fireEvent.press(screen.getByLabelText('Next month'));
  }
  const day = screen.queryByTestId(`calendar-day-${targetKey}`);
  if (!day) {
    throw new Error(`Calendar never showed ${targetKey}`);
  }
  await fireEvent.press(day);
}

const clients: QueryClient[] = [];
let fetchMock: jest.Mock<Promise<Response>, FetchArgs>;

function mockRoutes(routes: Record<string, RouteHandler>): void {
  fetchMock.mockImplementation(async (input, init) => {
    const url = urlOf(input);
    const handler = routes[url];
    if (!handler) {
      throw new Error(`Unexpected request in test: ${url}`);
    }
    return handler(url, init);
  });
}

async function renderScreen() {
  const queryClient = createQueryClient();
  clients.push(queryClient);
  return render(
    <SafeAreaProvider initialMetrics={METRICS}>
      <QueryClientProvider client={queryClient}>
        <ScoreboardScreen />
      </QueryClientProvider>
    </SafeAreaProvider>,
  );
}

function appStateListeners(): Array<(state: AppStateStatus) => void> {
  const calls = jest.mocked(AppState.addEventListener).mock.calls as unknown as Array<
    [string, (state: AppStateStatus) => void]
  >;
  return calls.filter(([event]) => event === 'change').map(([, handler]) => handler);
}

beforeEach(async () => {
  await AsyncStorage.clear();
  jest.clearAllMocks();
  fetchMock = jest.fn<Promise<Response>, FetchArgs>();
  globalThis.fetch = fetchMock as unknown as typeof fetch;
});

afterEach(async () => {
  await cleanup();
  for (const client of clients.splice(0)) {
    client.clear();
  }
  globalThis.fetch = originalFetch;
  jest.useRealTimers();
  jest.restoreAllMocks();
});

describe('ScoreboardScreen', () => {
  it('shows a loading skeleton, NFL tab and today selected while the first request is pending', async () => {
    mockRoutes({
      [scoreboardUrlFor('nfl', today)]: (_url, init) =>
        new Promise<Response>((_resolve, reject) => {
          init?.signal?.addEventListener('abort', () => reject(makeAbortError()));
        }),
    });

    await renderScreen();

    expect(await screen.findByTestId('board-loading')).toBeOnTheScreen();
    expect(screen.getByLabelText('Loading scores')).toBeOnTheScreen();
    expect(screen.queryByTestId('board-list')).toBeNull();
    expect(screen.queryByTestId('board-error')).toBeNull();

    expect(screen.getByText('mini-score')).toBeOnTheScreen();
    expect(screen.getByRole('tab', { name: 'NFL scores' })).toBeSelected();
    expect(screen.getByRole('tab', { name: 'MLB scores' })).not.toBeSelected();
    expect(screen.getByLabelText(todayLabel)).toBeSelected();
    expect(screen.getAllByTestId(/^date-chip-/)).toHaveLength(15);
    expect(screen.getByTestId('selected-date-label')).toHaveTextContent(formatMediumDate(today));

    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1));
    expect(urlOf(fetchMock.mock.calls[0]?.[0] ?? '')).toBe(scoreboardUrlFor('nfl', today));
  });

  it('renders loaded rows with scores, live indicator, details and the updated-ago label', async () => {
    mockRoutes({
      [scoreboardUrlFor('nfl', today)]: () => mockResponse(todayBoard, { etag: '"nfl-v1"' }),
    });

    await renderScreen();

    expect(await screen.findByLabelText('BAL at CIN, 24 to 27, Final')).toBeOnTheScreen();
    expect(screen.getByLabelText('KC at BUF, 10 to 14, live, Q3 8:15')).toBeOnTheScreen();
    expect(screen.getByLabelText('SEA at LAR, 8:20 PM')).toBeOnTheScreen();
    expect(screen.getByTestId('live-indicator')).toBeOnTheScreen();
    expect(screen.getByText('Final')).toBeOnTheScreen();
    expect(screen.getByText('Q3 8:15')).toBeOnTheScreen();
    expect(screen.getByText('8:20 PM')).toBeOnTheScreen();
    // Pre-game scores are hidden.
    expect(screen.queryByText('0')).toBeNull();

    expect(screen.getByTestId('updated-ago')).toHaveTextContent(/^Updated \d+s ago$/);
    expect(screen.queryByTestId('board-loading')).toBeNull();
    expect(screen.queryByTestId('offline-banner')).toBeNull();
    expect(screen.queryByTestId('board-empty')).toBeNull();

    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [url, init] = fetchMock.mock.calls[0] ?? [];
    expect(urlOf(url ?? '')).toBe(scoreboardUrlFor('nfl', today));
    expect(init?.method).toBe('GET');
    expect(headersOf(init)).toEqual({ Accept: 'application/json' });
  });

  it('shows the empty state when there are no games on the date', async () => {
    mockRoutes({
      [scoreboardUrlFor('nfl', today)]: () =>
        mockResponse(makeBoard([], { date: today }), { etag: '"empty"' }),
    });

    await renderScreen();

    expect(await screen.findByText('No games on this date')).toBeOnTheScreen();
    expect(screen.getByTestId('board-empty')).toBeOnTheScreen();
    expect(screen.queryByTestId('offline-banner')).toBeNull();
    expect(screen.getByTestId('updated-ago')).toHaveTextContent(/^Updated \d+s ago$/);
  });

  it('shows an initial error with Retry and recovers when Retry is pressed', async () => {
    let calls = 0;
    mockRoutes({
      [scoreboardUrlFor('nfl', today)]: () => {
        calls += 1;
        if (calls === 1) {
          return mockResponse({ message: 'Upstream scoreboard timed out' }, { status: 503 });
        }
        return mockResponse(makeBoard([nflFinal], { date: today }), { etag: '"nfl-v1"' });
      },
    });

    await renderScreen();

    expect(await screen.findByTestId('board-error')).toBeOnTheScreen();
    expect(screen.getByText("Couldn't load scores")).toBeOnTheScreen();
    expect(screen.getByText("Couldn't load scores: Upstream scoreboard timed out")).toBeOnTheScreen();
    expect(screen.queryByTestId('board-list')).toBeNull();
    expect(screen.queryByTestId('offline-banner')).toBeNull();

    await fireEvent.press(screen.getByRole('button', { name: 'Retry' }));

    expect(await screen.findByLabelText('BAL at CIN, 24 to 27, Final')).toBeOnTheScreen();
    expect(screen.queryByTestId('board-error')).toBeNull();
    expect(fetchMock).toHaveBeenCalledTimes(2);
    // The failed first attempt did not poison the cache with an ETag.
    expect(headersOf(fetchMock.mock.calls[1]?.[1])).toEqual({ Accept: 'application/json' });
  });

  it('shows cached scores with an offline banner when the refresh fails', async () => {
    const cached = makeSnapshot(makeBoard([nflFinal], { date: today }), {
      etag: '"cached-v1"',
      savedAt: Date.now() - 120_000,
    });
    await writeSnapshot('nfl', today, cached);
    mockRoutes({
      [scoreboardUrlFor('nfl', today)]: () => Promise.reject(new TypeError('Network request failed')),
    });

    await renderScreen();

    expect(await screen.findByLabelText('BAL at CIN, 24 to 27, Final')).toBeOnTheScreen();
    expect(await screen.findByText('Offline — showing cached scores')).toBeOnTheScreen();
    expect(screen.getByTestId('offline-banner')).toBeOnTheScreen();
    expect(screen.queryByTestId('board-error')).toBeNull();
    expect(screen.queryByTestId('board-loading')).toBeNull();
    expect(screen.getByTestId('updated-ago')).toHaveTextContent(/^Updated \d+[smhd] ago$/);

    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(headersOf(fetchMock.mock.calls[0]?.[1])).toEqual({
      Accept: 'application/json',
      'If-None-Match': '"cached-v1"',
    });
  });

  it('hydrates from a cached snapshot without a loading flash, then revalidates with If-None-Match', async () => {
    const cached = makeSnapshot(makeBoard([nflFinal], { date: today }), {
      etag: '"cached-v1"',
      savedAt: Date.now() - 60_000,
    });
    await writeSnapshot('nfl', today, cached);
    let resolveFetch: ((response: Response) => void) | undefined;
    mockRoutes({
      [scoreboardUrlFor('nfl', today)]: (_url, init) =>
        new Promise<Response>((resolve, reject) => {
          resolveFetch = resolve;
          init?.signal?.addEventListener('abort', () => reject(makeAbortError()));
        }),
    });

    await renderScreen();

    // Cached rows are on screen immediately; the skeleton never replaces them.
    expect(screen.getByLabelText('BAL at CIN, 24 to 27, Final')).toBeOnTheScreen();
    expect(screen.queryByTestId('board-loading')).toBeNull();

    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1));
    expect(headersOf(fetchMock.mock.calls[0]?.[1])['If-None-Match']).toBe('"cached-v1"');

    // 304 Not Modified: keep the cached board, reset the age, no error banner.
    await act(async () => {
      resolveFetch?.(mockStatus(304));
    });

    await waitFor(() => expect(screen.getByTestId('updated-ago')).toHaveTextContent('Updated 0s ago'));
    expect(screen.getByLabelText('BAL at CIN, 24 to 27, Final')).toBeOnTheScreen();
    expect(screen.queryByTestId('offline-banner')).toBeNull();
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it('switches between NFL and MLB tabs and queries the other league', async () => {
    mockRoutes({
      [scoreboardUrlFor('nfl', today)]: () => mockResponse(todayBoard, { etag: '"nfl"' }),
      [scoreboardUrlFor('mlb', today)]: () => mockResponse(mlbTodayBoard, { etag: '"mlb"' }),
    });

    await renderScreen();
    expect(await screen.findByLabelText('BAL at CIN, 24 to 27, Final')).toBeOnTheScreen();
    expect(screen.getByRole('tab', { name: 'NFL scores' })).toBeSelected();

    await fireEvent.press(screen.getByRole('tab', { name: 'MLB scores' }));

    expect(await screen.findByLabelText('NYY at BOS, 3 to 5, Final')).toBeOnTheScreen();
    expect(screen.queryByLabelText('BAL at CIN, 24 to 27, Final')).toBeNull();
    expect(screen.getByRole('tab', { name: 'MLB scores' })).toBeSelected();
    expect(screen.getByRole('tab', { name: 'NFL scores' })).not.toBeSelected();
    expect(fetchMock.mock.calls.map(([input]) => urlOf(input ?? ''))).toEqual([
      scoreboardUrlFor('nfl', today),
      scoreboardUrlFor('mlb', today),
    ]);

    // Switching back uses the in-memory NFL snapshot immediately: no loading
    // skeleton and no refetch while it is still fresh.
    await fireEvent.press(screen.getByRole('tab', { name: 'NFL scores' }));
    expect(screen.queryByTestId('board-loading')).toBeNull();
    expect(screen.getByLabelText('BAL at CIN, 24 to 27, Final')).toBeOnTheScreen();
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it('shows an MLB line score from the API and no line score for NFL games', async () => {
    mockRoutes({
      [scoreboardUrlFor('nfl', today)]: () => mockResponse(todayBoard, { etag: '"nfl"' }),
      [scoreboardUrlFor('mlb', today)]: () =>
        mockResponse(mlbInningsBoard, { etag: '"mlb-innings"' }),
    });

    await renderScreen();
    expect(await screen.findByLabelText('BAL at CIN, 24 to 27, Final')).toBeOnTheScreen();
    expect(screen.queryAllByTestId(/^line-score-/)).toHaveLength(0);

    await fireEvent.press(screen.getByRole('tab', { name: 'MLB scores' }));

    const lineScore = await screen.findByTestId('line-score-mlb-innings');
    expect(lineScore).toBeOnTheScreen();
    expect(
      screen.getByLabelText(
        'MIA at PHI, 0 to 7, Final, line score: MIA 0 0 0 0 0 0 0 0 0, PHI 0 1 2 0 2 0 0 2 0',
      ),
    ).toBeOnTheScreen();
    const header = within(lineScore).getByTestId('line-score-mlb-innings-header');
    expect(within(header).getAllByText(/^\d+$/)).toHaveLength(9);
    expect(within(lineScore).getByTestId('line-score-mlb-innings-home-2')).toHaveTextContent('1');
    expect(within(lineScore).getByTestId('line-score-mlb-innings-away-9')).toHaveTextContent('0');
    expect(screen.queryByTestId('line-score-nfl-final')).toBeNull();
  });

  it('shows an NFL quarter table from the API and keeps MLB innings separate', async () => {
    mockRoutes({
      [scoreboardUrlFor('nfl', today)]: () => mockResponse(nflQuartersBoard, { etag: '"nfl-q"' }),
      [scoreboardUrlFor('mlb', today)]: () =>
        mockResponse(mlbInningsBoard, { etag: '"mlb-innings"' }),
    });

    await renderScreen();

    const quarterTable = await screen.findByTestId('quarter-score-nfl-quarters');
    expect(quarterTable).toBeOnTheScreen();
    const header = within(quarterTable).getByTestId('quarter-score-nfl-quarters-header');
    expect(within(header).getByTestId('quarter-score-nfl-quarters-period-1')).toHaveTextContent('1');
    expect(within(header).getByTestId('quarter-score-nfl-quarters-period-4')).toHaveTextContent('4');
    expect(within(header).getByTestId('quarter-score-nfl-quarters-final')).toHaveTextContent('F');
    expect(screen.getByTestId('quarter-score-nfl-quarters-away-1')).toHaveTextContent('7');
    expect(screen.getByTestId('quarter-score-nfl-quarters-home-4')).toHaveTextContent('13');
    expect(screen.getByTestId('quarter-score-nfl-quarters-final-away')).toHaveTextContent('10');
    expect(screen.getByTestId('quarter-score-nfl-quarters-final-home')).toHaveTextContent('36');
    expect(
      screen.getByLabelText('BAL at BUF, 10 to 36, Final, quarters: BAL 7 0 3 0, BUF 10 6 7 13'),
    ).toBeOnTheScreen();
    expect(screen.queryAllByTestId(/^line-score-/)).toHaveLength(0);

    await fireEvent.press(screen.getByRole('tab', { name: 'MLB scores' }));

    const lineScore = await screen.findByTestId('line-score-mlb-innings');
    expect(lineScore).toBeOnTheScreen();
    expect(within(lineScore).getByTestId('line-score-mlb-innings-home-2')).toHaveTextContent('1');
    expect(screen.queryAllByTestId(/^quarter-score-/)).toHaveLength(0);
  });

  it('selects another date from the strip and queries that date', async () => {
    if (!tomorrowDay) {
      throw new Error('Expected a tomorrow chip in the date strip');
    }
    mockRoutes({
      [scoreboardUrlFor('nfl', today)]: () => mockResponse(makeBoard([nflFinal], { date: today }), { etag: '"today"' }),
      [scoreboardUrlFor('nfl', tomorrow)]: () =>
        mockResponse(tomorrowBoard, { etag: '"tomorrow"' }),
    });

    await renderScreen();
    expect(await screen.findByLabelText('BAL at CIN, 24 to 27, Final')).toBeOnTheScreen();
    expect(screen.getByLabelText(todayLabel)).toBeSelected();

    await fireEvent.press(screen.getByLabelText(tomorrowDay.accessibilityLabel));

    expect(await screen.findByLabelText('NYJ at NE, 7 to 10, Final')).toBeOnTheScreen();
    expect(screen.queryByLabelText('BAL at CIN, 24 to 27, Final')).toBeNull();
    expect(screen.getByLabelText(tomorrowDay.accessibilityLabel)).toBeSelected();
    expect(screen.getByLabelText(todayLabel)).not.toBeSelected();
    expect(screen.getByTestId('selected-date-label')).toHaveTextContent(formatMediumDate(tomorrow, today));
    expect(fetchMock.mock.calls.map(([input]) => urlOf(input ?? ''))).toEqual([
      scoreboardUrlFor('nfl', today),
      scoreboardUrlFor('nfl', tomorrow),
    ]);
  });

  it('pull-to-refresh refetches conditionally and updates the rows', async () => {
    let calls = 0;
    mockRoutes({
      [scoreboardUrlFor('nfl', today)]: () => {
        calls += 1;
        return calls === 1
          ? mockResponse(makeBoard([nflFinal], { date: today }), { etag: '"v1"' })
          : mockResponse(makeBoard([nflUpdatedFinal], { date: today }), { etag: '"v2"' });
      },
    });

    await renderScreen();
    expect(await screen.findByLabelText('BAL at CIN, 24 to 27, Final')).toBeOnTheScreen();

    // The RefreshControl element is passed through FlatList to the native scroll
    // view; invoking its onRefresh is what a pull-to-refresh gesture triggers.
    const list = screen.getByTestId('board-list');
    const refreshControl = list.props.refreshControl as
      | { props: { onRefresh?: () => void; refreshing?: boolean } }
      | undefined;
    expect(refreshControl?.props.onRefresh).toEqual(expect.any(Function));
    await act(async () => {
      refreshControl?.props.onRefresh?.();
    });

    expect(await screen.findByLabelText('BAL at CIN, 31 to 27, Final')).toBeOnTheScreen();
    expect(screen.queryByLabelText('BAL at CIN, 24 to 27, Final')).toBeNull();
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(headersOf(fetchMock.mock.calls[1]?.[1])['If-None-Match']).toBe('"v1"');
  });

  it('polls every 30s while a live game is showing, stops once final, and pauses in the background', async () => {
    jest.useFakeTimers();
    const responses = [nflLive, nflLiveFinal, nflLiveFinal];
    let call = 0;
    mockRoutes({
      [scoreboardUrlFor('nfl', today)]: () => {
        const game = responses[Math.min(call, responses.length - 1)] ?? nflLiveFinal;
        call += 1;
        return mockResponse(makeBoard([game], { date: today }), { etag: `"v${call}"` });
      },
    });

    await renderScreen();
    expect(await screen.findByLabelText('KC at BUF, 10 to 14, live, Q3 8:15')).toBeOnTheScreen();
    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1));

    // Well before 30s: still only the initial fetch.
    await act(async () => {
      await jest.advanceTimersByTimeAsync(20_000);
    });
    expect(fetchMock).toHaveBeenCalledTimes(1);

    // Past the 30s mark the live board polls again.
    await act(async () => {
      await jest.advanceTimersByTimeAsync(15_000);
    });
    expect(await screen.findByLabelText('KC at BUF, 10 to 14, Final')).toBeOnTheScreen();
    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(2));

    // Final board => no interval at all.
    await act(async () => {
      await jest.advanceTimersByTimeAsync(90_000);
    });
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it('does not poll a live board while the app is in the background, and resumes when active', async () => {
    jest.useFakeTimers();
    let call = 0;
    mockRoutes({
      [scoreboardUrlFor('nfl', today)]: () => {
        call += 1;
        return mockResponse(makeBoard([nflLive], { date: today }), { etag: `"v${call}"` });
      },
    });

    await renderScreen();
    expect(await screen.findByLabelText('KC at BUF, 10 to 14, live, Q3 8:15')).toBeOnTheScreen();
    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1));

    const listeners = appStateListeners();
    expect(listeners.length).toBeGreaterThan(0);

    // Background: no polling even with a live game.
    await act(async () => {
      for (const listener of listeners) {
        listener('background');
      }
    });
    await act(async () => {
      await jest.advanceTimersByTimeAsync(120_000);
    });
    expect(fetchMock).toHaveBeenCalledTimes(1);

    // Foreground: polling resumes and the next 30s tick refetches.
    await act(async () => {
      for (const listener of listeners) {
        listener('active');
      }
    });
    await act(async () => {
      await jest.advanceTimersByTimeAsync(30_000);
    });
    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(2));
  });
});

describe('ScoreboardScreen calendar date picker', () => {
  it('opens the calendar from the date button on the selected month', async () => {
    mockRoutes({
      [scoreboardUrlFor('nfl', today)]: () => mockResponse(todayBoard, { etag: '"today"' }),
    });

    await renderScreen();
    expect(await screen.findByLabelText('BAL at CIN, 24 to 27, Final')).toBeOnTheScreen();

    const openButton = screen.getByTestId('open-date-picker');
    expect(openButton).toHaveAccessibleName(`Change date, currently ${formatLongDate(today)}`);
    expect(openButton).toHaveProp('accessibilityHint', 'Opens a calendar to pick another date');
    expect(
      screen.getByRole('button', { name: `Change date, currently ${formatLongDate(today)}` }),
    ).toBe(openButton);
    expect(screen.getByTestId('selected-date-label')).toHaveTextContent(
      formatMediumDate(today, today),
    );
    expect(screen.queryByTestId('jump-to-today')).toBeNull();
    expect(screen.queryByTestId('calendar-month-label')).toBeNull();

    await fireEvent.press(openButton);

    expect(screen.getByTestId('calendar-month-label')).toHaveTextContent(monthLabelFor(today));
    expect(screen.getByTestId(`calendar-day-${today}`)).toBeSelected();
    expect(screen.getByTestId(`calendar-day-${today}`)).toHaveAccessibleName(todayLabel);
    expect(screen.queryByTestId('jump-to-today')).toBeNull();
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it('picks a date outside the ±7-day strip, queries it and re-centres the strip on it', async () => {
    mockRoutes({
      [scoreboardUrlFor('nfl', today)]: () => mockResponse(todayBoard, { etag: '"today"' }),
      [scoreboardUrlFor('nfl', target)]: () => mockResponse(targetBoard, { etag: '"target"' }),
    });

    await renderScreen();
    expect(await screen.findByLabelText('BAL at CIN, 24 to 27, Final')).toBeOnTheScreen();
    expect(screen.queryByTestId(`date-chip-${target}`)).toBeNull();
    expect(screen.getByTestId(`date-chip-${today}`)).toBeSelected();

    await pickDateInCalendar(target);

    expect(await screen.findByLabelText('GB at DET, 21 to 24, Final')).toBeOnTheScreen();
    expect(screen.queryByTestId('calendar-month-label')).toBeNull();
    expect(screen.getByTestId('selected-date-label')).toHaveTextContent(
      formatMediumDate(target, today),
    );
    expect(screen.getByTestId('open-date-picker')).toHaveAccessibleName(
      `Change date, currently ${formatLongDate(target)}`,
    );

    const chips = screen.getAllByTestId(/^date-chip-/);
    expect(chips).toHaveLength(15);
    expect(chips[0]).toHaveProp('testID', `date-chip-${addDays(target, -7)}`);
    expect(chips[7]).toHaveProp('testID', `date-chip-${target}`);
    expect(chips[7]).toBeSelected();
    expect(chips[14]).toHaveProp('testID', `date-chip-${addDays(target, 7)}`);
    // Today is no longer inside the visible window.
    expect(screen.queryByTestId(`date-chip-${today}`)).toBeNull();
    expect(screen.queryByLabelText(todayLabel)).toBeNull();
    expect(
      chips.every((chip) => !String(chip.props.accessibilityLabel).startsWith('Today, ')),
    ).toBe(true);

    const jumpButton = screen.getByTestId('jump-to-today');
    expect(jumpButton).toHaveAccessibleName('Jump to today');
    expect(fetchMock.mock.calls.map(([input]) => urlOf(input ?? ''))).toEqual([
      scoreboardUrlFor('nfl', today),
      scoreboardUrlFor('nfl', target),
    ]);
  });

  it('returns to today from the "Jump to today" pill after browsing another date', async () => {
    mockRoutes({
      [scoreboardUrlFor('nfl', today)]: () => mockResponse(todayBoard, { etag: '"today"' }),
      [scoreboardUrlFor('nfl', target)]: () => mockResponse(targetBoard, { etag: '"target"' }),
    });

    await renderScreen();
    expect(await screen.findByLabelText('BAL at CIN, 24 to 27, Final')).toBeOnTheScreen();

    await pickDateInCalendar(target);
    expect(await screen.findByLabelText('GB at DET, 21 to 24, Final')).toBeOnTheScreen();
    expect(screen.getByTestId('jump-to-today')).toBeOnTheScreen();

    await fireEvent.press(screen.getByTestId('jump-to-today'));

    expect(await screen.findByLabelText('BAL at CIN, 24 to 27, Final')).toBeOnTheScreen();
    expect(screen.getByTestId('selected-date-label')).toHaveTextContent(
      formatMediumDate(today, today),
    );
    const chips = screen.getAllByTestId(/^date-chip-/);
    expect(chips).toHaveLength(15);
    expect(chips[0]).toHaveProp('testID', `date-chip-${addDays(today, -7)}`);
    expect(chips[7]).toHaveProp('testID', `date-chip-${today}`);
    expect(chips[7]).toBeSelected();
    expect(screen.queryByTestId(`date-chip-${target}`)).toBeNull();
    expect(screen.queryByTestId('jump-to-today')).toBeNull();
    expect(screen.getByText('Today')).toBeOnTheScreen();
    // Today's board is still cached and fresh, so no extra request is needed.
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it('returns to today from the calendar\'s Today button', async () => {
    mockRoutes({
      [scoreboardUrlFor('nfl', today)]: () => mockResponse(todayBoard, { etag: '"today"' }),
      [scoreboardUrlFor('nfl', target)]: () => mockResponse(targetBoard, { etag: '"target"' }),
    });

    await renderScreen();
    expect(await screen.findByLabelText('BAL at CIN, 24 to 27, Final')).toBeOnTheScreen();

    await pickDateInCalendar(target);
    expect(await screen.findByLabelText('GB at DET, 21 to 24, Final')).toBeOnTheScreen();

    await fireEvent.press(screen.getByTestId('open-date-picker'));
    // The calendar reopens on the picked date's month and marks it selected.
    expect(screen.getByTestId('calendar-month-label')).toHaveTextContent(monthLabelFor(target));
    expect(screen.getByTestId(`calendar-day-${target}`)).toBeSelected();

    // Browse to a different month before using the footer shortcut.
    await fireEvent.press(screen.getByLabelText('Next month'));
    expect(screen.getByTestId('calendar-month-label')).toHaveTextContent(monthLabelFor(target, 1));
    await fireEvent.press(screen.getByTestId('calendar-today'));

    expect(await screen.findByLabelText('BAL at CIN, 24 to 27, Final')).toBeOnTheScreen();
    expect(screen.queryByTestId('calendar-month-label')).toBeNull();
    expect(screen.getByTestId('selected-date-label')).toHaveTextContent(
      formatMediumDate(today, today),
    );
    const chips = screen.getAllByTestId(/^date-chip-/);
    expect(chips).toHaveLength(15);
    expect(chips[0]).toHaveProp('testID', `date-chip-${addDays(today, -7)}`);
    expect(chips[7]).toHaveProp('testID', `date-chip-${today}`);
    expect(chips[7]).toBeSelected();
    expect(screen.queryByTestId(`date-chip-${target}`)).toBeNull();
    expect(screen.queryByTestId('jump-to-today')).toBeNull();
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it('leaves the selection and strip unchanged when the picker is closed without picking', async () => {
    mockRoutes({
      [scoreboardUrlFor('nfl', today)]: () => mockResponse(todayBoard, { etag: '"today"' }),
    });

    await renderScreen();
    expect(await screen.findByLabelText('BAL at CIN, 24 to 27, Final')).toBeOnTheScreen();
    const chipsBefore = screen.getAllByTestId(/^date-chip-/).map((chip) => chip.props.testID);
    expect(chipsBefore).toHaveLength(15);

    // Close button, after browsing to another month.
    await fireEvent.press(screen.getByTestId('open-date-picker'));
    await fireEvent.press(screen.getByLabelText('Next month'));
    expect(screen.getByTestId('calendar-month-label')).toHaveTextContent(monthLabelFor(today, 1));
    await fireEvent.press(screen.getByTestId('calendar-close'));
    expect(screen.queryByTestId('calendar-month-label')).toBeNull();

    // Dimmed backdrop.
    await fireEvent.press(screen.getByTestId('open-date-picker'));
    await fireEvent.press(screen.getByTestId('calendar-backdrop'));
    expect(screen.queryByTestId('calendar-month-label')).toBeNull();

    // Android hardware back button.
    await fireEvent.press(screen.getByTestId('open-date-picker'));
    await fireEvent(screen.getByTestId('date-picker-modal'), 'requestClose');
    expect(screen.queryByTestId('calendar-month-label')).toBeNull();

    expect(screen.getByTestId('selected-date-label')).toHaveTextContent(
      formatMediumDate(today, today),
    );
    expect(screen.getAllByTestId(/^date-chip-/).map((chip) => chip.props.testID)).toEqual(chipsBefore);
    expect(screen.getByTestId(`date-chip-${today}`)).toBeSelected();
    expect(screen.queryByTestId('jump-to-today')).toBeNull();
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it('keeps the recentred strip in place when a chip inside it is pressed', async () => {
    mockRoutes({
      [scoreboardUrlFor('nfl', today)]: () => mockResponse(todayBoard, { etag: '"today"' }),
      [scoreboardUrlFor('nfl', target)]: () => mockResponse(targetBoard, { etag: '"target"' }),
      [scoreboardUrlFor('nfl', targetDayAfter)]: () =>
        mockResponse(targetNextBoard, { etag: '"target-next"' }),
    });

    await renderScreen();
    expect(await screen.findByLabelText('BAL at CIN, 24 to 27, Final')).toBeOnTheScreen();

    await pickDateInCalendar(target);
    expect(await screen.findByLabelText('GB at DET, 21 to 24, Final')).toBeOnTheScreen();

    // A strip chip only changes the selection; the window stays centred on target.
    await fireEvent.press(screen.getByTestId(`date-chip-${targetDayAfter}`));

    expect(await screen.findByLabelText('CHI at MIN, 17 to 20, Final')).toBeOnTheScreen();
    expect(screen.getByTestId('selected-date-label')).toHaveTextContent(
      formatMediumDate(targetDayAfter, today),
    );
    const chips = screen.getAllByTestId(/^date-chip-/);
    expect(chips[0]).toHaveProp('testID', `date-chip-${addDays(target, -7)}`);
    expect(chips[7]).toHaveProp('testID', `date-chip-${target}`);
    expect(chips[7]).not.toBeSelected();
    expect(chips[8]).toHaveProp('testID', `date-chip-${targetDayAfter}`);
    expect(chips[8]).toBeSelected();
    expect(screen.getByTestId('jump-to-today')).toBeOnTheScreen();
    expect(fetchMock.mock.calls.map(([input]) => urlOf(input ?? ''))).toEqual([
      scoreboardUrlFor('nfl', today),
      scoreboardUrlFor('nfl', target),
      scoreboardUrlFor('nfl', targetDayAfter),
    ]);
  });

  it('links to the Mini Score website and offers the tip button only where TIP_URL is set', async () => {
    const openURL = jest.spyOn(Linking, 'openURL').mockResolvedValue(true as never);
    try {
      mockRoutes({
        [scoreboardUrlFor('nfl', today)]: () => mockResponse(todayBoard, { etag: '"today"' }),
      });

      await renderScreen();
      expect(await screen.findByLabelText('BAL at CIN, 24 to 27, Final')).toBeOnTheScreen();

      expect(screen.getByText('mini-score website ↗')).toBeOnTheScreen();
      if (TIP_URL) {
        expect(screen.getByTestId('open-tip')).toBeOnTheScreen();
        expect(screen.getByText('♥ Tip the developer')).toBeOnTheScreen();
      } else {
        expect(screen.queryByTestId('open-tip')).toBeNull();
      }

      await fireEvent.press(screen.getByLabelText('Open the Mini Score website'));
      expect(openURL).toHaveBeenCalledWith(DEFAULT_WEBSITE_URL);
    } finally {
      openURL.mockRestore();
    }
  });
});
