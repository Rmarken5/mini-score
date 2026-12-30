import AsyncStorage from '@react-native-async-storage/async-storage';

import { clearSnapshot, readSnapshot, scoreboardCacheKey, writeSnapshot } from '../cache';
import { TEST_DATE, makeBoard, makeGame, makeSnapshot } from '../../test/fixtures';

describe('scoreboard snapshot cache', () => {
  beforeEach(async () => {
    await AsyncStorage.clear();
    jest.clearAllMocks();
  });

  it('uses a distinct key per league and date', () => {
    expect(scoreboardCacheKey('nfl', '2026-12-30')).toBe('miniscore:scoreboard:v1:nfl:2026-12-30');
    expect(scoreboardCacheKey('mlb', '2026-12-30')).toBe('miniscore:scoreboard:v1:mlb:2026-12-30');
    expect(scoreboardCacheKey('nfl', '2026-12-30')).not.toBe(scoreboardCacheKey('nfl', '2026-12-31'));
  });

  it('writes and reads back a snapshot', async () => {
    const board = makeBoard([makeGame({ id: '1', status: 'final', detail: 'Final' })]);
    const snapshot = makeSnapshot(board, { etag: '"abc123"', savedAt: 1_800_000_000_000 });

    await writeSnapshot('nfl', TEST_DATE, snapshot);

    expect(AsyncStorage.setItem).toHaveBeenCalledWith(
      scoreboardCacheKey('nfl', TEST_DATE),
      JSON.stringify(snapshot),
    );
    await expect(readSnapshot('nfl', TEST_DATE)).resolves.toEqual(snapshot);
  });

  it('returns null when nothing is cached', async () => {
    await expect(readSnapshot('mlb', TEST_DATE)).resolves.toBeNull();
  });

  it('returns null for corrupt JSON', async () => {
    await AsyncStorage.setItem(scoreboardCacheKey('nfl', TEST_DATE), '{not json');
    await expect(readSnapshot('nfl', TEST_DATE)).resolves.toBeNull();
  });

  it.each([
    ['missing etag', { board: makeBoard([]), savedAt: 1 }],
    ['non-numeric savedAt', { etag: '"x"', board: makeBoard([]), savedAt: 'yesterday' }],
    ['missing board', { etag: '"x"', savedAt: 1 }],
    ['malformed game list', { etag: '"x"', savedAt: 1, board: { date: TEST_DATE, league: 'nfl', games: 'none' } }],
    ['unknown game status', {
      etag: '"x"',
      savedAt: 1,
      board: { date: TEST_DATE, league: 'nfl', games: [{ ...makeGame({ id: '1' }), status: 'halftime' }] },
    }],
  ])('rejects a snapshot with %s', async (_label, payload) => {
    await AsyncStorage.setItem(scoreboardCacheKey('nfl', TEST_DATE), JSON.stringify(payload));
    await expect(readSnapshot('nfl', TEST_DATE)).resolves.toBeNull();
  });

  it('rejects a snapshot stored under the wrong league or date key', async () => {
    await AsyncStorage.setItem(scoreboardCacheKey('nfl', TEST_DATE), JSON.stringify(makeSnapshot(makeBoard([]))));
    await expect(readSnapshot('mlb', TEST_DATE)).resolves.toBeNull();
    await expect(readSnapshot('nfl', '2026-12-31')).resolves.toBeNull();
  });

  it('returns null instead of throwing when storage fails', async () => {
    jest.mocked(AsyncStorage.getItem).mockRejectedValueOnce(new Error('disk unavailable'));
    await expect(readSnapshot('nfl', TEST_DATE)).resolves.toBeNull();
    // The mock's default implementation is still intact for later reads.
    await expect(readSnapshot('nfl', TEST_DATE)).resolves.toBeNull();
  });

  it('clears only the requested league/date snapshot', async () => {
    const snapshot = makeSnapshot(makeBoard([]));
    const nextDaySnapshot = makeSnapshot(makeBoard([], { date: '2026-12-31' }));
    const mlbSnapshot = makeSnapshot(makeBoard([], { league: 'mlb' }));
    await writeSnapshot('nfl', TEST_DATE, snapshot);
    await writeSnapshot('nfl', '2026-12-31', nextDaySnapshot);
    await writeSnapshot('mlb', TEST_DATE, mlbSnapshot);

    await clearSnapshot('nfl', TEST_DATE);

    await expect(readSnapshot('nfl', TEST_DATE)).resolves.toBeNull();
    await expect(readSnapshot('nfl', '2026-12-31')).resolves.not.toBeNull();
    await expect(readSnapshot('mlb', TEST_DATE)).resolves.not.toBeNull();
  });
});
