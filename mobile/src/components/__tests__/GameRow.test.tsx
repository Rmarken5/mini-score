import { render, screen, within } from '@testing-library/react-native';

import { GameRow, getGameAccessibilityLabel } from '../GameRow';
import { lightPalette } from '../../theme';
import { makeGame } from '../../test/fixtures';

describe('GameRow', () => {
  it('hides scores and shows abbreviations + detail for pre games', async () => {
    const game = makeGame({
      id: 'pre-1',
      status: 'pre',
      detail: '7:05 PM',
      away: { abbr: 'BAL', score: 7 },
      home: { abbr: 'CIN', score: 3 },
    });
    await render(<GameRow game={game} />);

    expect(screen.getByText('BAL')).toBeOnTheScreen();
    expect(screen.getByText('CIN')).toBeOnTheScreen();
    expect(screen.getByText('7:05 PM')).toBeOnTheScreen();
    // Even non-zero scores must stay hidden for pre games.
    expect(screen.queryByText('7')).toBeNull();
    expect(screen.queryByText('3')).toBeNull();
    expect(screen.queryByTestId('live-indicator')).toBeNull();
    expect(screen.getByLabelText('BAL at CIN, 7:05 PM')).toBeOnTheScreen();
  });

  it('shows scores, bolds the winner, and displays detail for final games', async () => {
    const game = makeGame({
      id: 'final-1',
      status: 'final',
      detail: 'Final',
      away: { abbr: 'BAL', score: 24 },
      home: { abbr: 'CIN', score: 27 },
    });
    await render(<GameRow game={game} />);

    const awayScore = screen.getByText('24');
    const homeScore = screen.getByText('27');
    expect(awayScore).toHaveStyle({ fontWeight: '600', color: lightPalette.textSecondary });
    expect(homeScore).toHaveStyle({ fontWeight: '800', color: lightPalette.text });
    expect(screen.getByText('Final')).toBeOnTheScreen();
    expect(screen.getByLabelText('BAL at CIN, 24 to 27, Final')).toBeOnTheScreen();
  });

  it('bolds the home team when the home side leads', async () => {
    const game = makeGame({
      id: 'final-2',
      status: 'final',
      detail: 'Final/OT',
      away: { abbr: 'KC', score: 17 },
      home: { abbr: 'BUF', score: 20 },
    });
    await render(<GameRow game={game} />);

    expect(screen.getByText('20')).toHaveStyle({ fontWeight: '800' });
    expect(screen.getByText('17')).toHaveStyle({ fontWeight: '600' });
    expect(screen.getByText('BUF')).toHaveStyle({ fontWeight: '800' });
    expect(screen.getByText('KC')).toHaveStyle({ fontWeight: '600' });
    expect(screen.getByLabelText('KC at BUF, 17 to 20, Final/OT')).toBeOnTheScreen();
  });

  it('keeps both scores equally weighted for a tie', async () => {
    const game = makeGame({
      id: 'tie-1',
      status: 'final',
      detail: 'Final',
      away: { abbr: 'NYJ', score: 10 },
      home: { abbr: 'NYG', score: 10 },
    });
    await render(<GameRow game={game} />);

    expect(screen.getAllByText('10')).toHaveLength(2);
    for (const score of screen.getAllByText('10')) {
      expect(score).toHaveStyle({ fontWeight: '600', color: lightPalette.text });
    }
  });

  it('shows a live indicator and accent detail for live games', async () => {
    const game = makeGame({
      id: 'live-1',
      status: 'live',
      detail: 'Q3 8:15',
      away: { abbr: 'BAL', score: 24 },
      home: { abbr: 'CIN', score: 21 },
    });
    await render(<GameRow game={game} />);

    const row = screen.getByTestId('game-row-live-1');
    expect(within(row).getByTestId('live-indicator')).toBeOnTheScreen();
    expect(screen.getByText('Q3 8:15')).toHaveStyle({ color: lightPalette.live, fontWeight: '800' });
    expect(screen.getByText('24')).toHaveStyle({ fontWeight: '800' });
    expect(screen.getByText('21')).toHaveStyle({ fontWeight: '600', color: lightPalette.textSecondary });
    expect(screen.getByLabelText('BAL at CIN, 24 to 21, live, Q3 8:15')).toBeOnTheScreen();
  });

  it.each([
    ['delayed', 'Rain delay'],
    ['postponed', 'Postponed'],
    ['canceled', 'Canceled'],
  ] as const)('gives %s games a muted, warning treatment', async (status, detail) => {
    const game = makeGame({
      id: `${status}-1`,
      status,
      detail,
      away: { abbr: 'BAL', score: 3 },
      home: { abbr: 'CIN', score: 0 },
    });
    await render(<GameRow game={game} />);

    expect(screen.getByText(detail)).toHaveStyle({ color: lightPalette.warn });
    expect(screen.getByText('BAL')).toHaveStyle({ color: lightPalette.textSecondary });
    expect(screen.getByText('CIN')).toHaveStyle({ color: lightPalette.textSecondary });
    // Warning statuses never bold a "winner".
    expect(screen.getByText('3')).toHaveStyle({ fontWeight: '600', color: lightPalette.textSecondary });
    expect(screen.queryByTestId('live-indicator')).toBeNull();
    expect(screen.getByLabelText(`BAL at CIN, 3 to 0, ${detail}`)).toBeOnTheScreen();
  });

  it('treats zero-zero as shown for warning statuses (only pre hides scores)', async () => {
    const game = makeGame({ id: 'pp-1', status: 'postponed', detail: 'Postponed' });
    await render(<GameRow game={game} />);

    expect(screen.getAllByText('0')).toHaveLength(2);
    expect(screen.getByText('Postponed')).toBeOnTheScreen();
  });
});

describe('getGameAccessibilityLabel', () => {
  it('formats pre, live and final labels', () => {
    expect(getGameAccessibilityLabel(makeGame({ id: '1', status: 'pre', detail: 'Thu, 8:15 PM' }))).toBe(
      'BAL at CIN, Thu, 8:15 PM',
    );
    expect(
      getGameAccessibilityLabel(
        makeGame({
          id: '2',
          status: 'live',
          detail: 'Top 7th',
          away: { abbr: 'NYY', score: 2 },
          home: { abbr: 'BOS', score: 4 },
        }),
      ),
    ).toBe('NYY at BOS, 2 to 4, live, Top 7th');
    expect(
      getGameAccessibilityLabel(
        makeGame({ id: '3', status: 'final', detail: 'Final', away: { abbr: 'BAL', score: 0 }, home: { abbr: 'CIN', score: 0 } }),
      ),
    ).toBe('BAL at CIN, 0 to 0, Final');
  });

  it('falls back to a status word when detail is blank', () => {
    expect(getGameAccessibilityLabel(makeGame({ id: '1', status: 'postponed', detail: '  ' }))).toBe(
      'BAL at CIN, 0 to 0, Postponed',
    );
    expect(getGameAccessibilityLabel(makeGame({ id: '2', status: 'pre', detail: '' }))).toBe(
      'BAL at CIN, Scheduled',
    );
  });
});
