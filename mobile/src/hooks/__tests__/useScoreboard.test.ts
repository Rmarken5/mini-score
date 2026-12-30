import { LIVE_POLL_INTERVAL_MS } from '../../config';
import { hasLiveGame, liveRefetchInterval, scoreboardQueryKey } from '../useScoreboard';
import { TEST_DATE, makeBoard, makeGame, makeSnapshot } from '../../test/fixtures';
import { isAppStateActive } from '../useAppActive';

const pre = makeGame({ id: 'pre', status: 'pre' });
const final = makeGame({ id: 'final', status: 'final', detail: 'Final' });
const live = makeGame({ id: 'live', status: 'live', detail: 'Q3 8:15' });

describe('scoreboardQueryKey', () => {
  it('uses the ["scoreboard", league, date] key', () => {
    expect(scoreboardQueryKey('nfl', TEST_DATE)).toEqual(['scoreboard', 'nfl', TEST_DATE]);
    expect(scoreboardQueryKey('mlb', TEST_DATE)).toEqual(['scoreboard', 'mlb', TEST_DATE]);
  });
});

describe('hasLiveGame / liveRefetchInterval', () => {
  it('detects live games on the board', () => {
    expect(hasLiveGame(makeSnapshot(makeBoard([pre, final])))).toBe(false);
    expect(hasLiveGame(makeSnapshot(makeBoard([pre, live, final])))).toBe(true);
    expect(hasLiveGame(makeSnapshot(makeBoard([])))).toBe(false);
    expect(hasLiveGame(undefined)).toBe(false);
    expect(hasLiveGame(null)).toBe(false);
  });

  it('polls every 30s only while a live game is showing and the app is active', () => {
    const liveSnapshot = makeSnapshot(makeBoard([live]));
    const finalSnapshot = makeSnapshot(makeBoard([final]));

    expect(liveRefetchInterval(liveSnapshot, true)).toBe(LIVE_POLL_INTERVAL_MS);
    expect(LIVE_POLL_INTERVAL_MS).toBe(30_000);

    // No live game => no polling.
    expect(liveRefetchInterval(finalSnapshot, true)).toBe(false);
    expect(liveRefetchInterval(makeSnapshot(makeBoard([])), true)).toBe(false);
    expect(liveRefetchInterval(undefined, true)).toBe(false);

    // Backgrounded app => never poll, even with a live game.
    expect(liveRefetchInterval(liveSnapshot, false)).toBe(false);
  });
});

describe('isAppStateActive', () => {
  it('treats only background and inactive as not active', () => {
    expect(isAppStateActive('active')).toBe(true);
    expect(isAppStateActive('background')).toBe(false);
    expect(isAppStateActive('inactive')).toBe(false);
    expect(isAppStateActive('unknown')).toBe(true);
    expect(isAppStateActive(null)).toBe(true);
    expect(isAppStateActive(undefined)).toBe(true);
  });
});
