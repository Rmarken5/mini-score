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

  it('renders a standard 9-inning MLB line score with header numbers and both rows', async () => {
    const game = makeGame({
      id: 'mlb-1',
      status: 'final',
      detail: 'Final',
      away: { abbr: 'MIA', score: 0 },
      home: { abbr: 'PHI', score: 7 },
      innings: {
        away: [0, 0, 0, 0, 0, 0, 0, 0, 0],
        home: [0, 1, 2, 0, 2, 0, 0, 2, 0],
      },
    });
    await render(<GameRow game={game} />);

    const lineScore = screen.getByTestId('line-score-mlb-1');
    const header = within(lineScore).getByTestId('line-score-mlb-1-header');
    expect(within(header).getAllByText(/^\d+$/)).toHaveLength(9);
    for (let inning = 1; inning <= 9; inning += 1) {
      const headerCell = within(header).getByTestId(`line-score-mlb-1-inning-${inning}`);
      expect(headerCell).toHaveTextContent(String(inning));
      expect(headerCell).toHaveStyle({ color: lightPalette.textTertiary, fontVariant: ['tabular-nums'] });
    }
    expect(within(header).queryByText('10')).toBeNull();

    const awayRow = within(lineScore).getByTestId('line-score-mlb-1-away');
    const homeRow = within(lineScore).getByTestId('line-score-mlb-1-home');
    expect(within(awayRow).getByText('MIA')).toBeOnTheScreen();
    expect(within(homeRow).getByText('PHI')).toBeOnTheScreen();

    const awayRuns = [0, 0, 0, 0, 0, 0, 0, 0, 0];
    const homeRuns = [0, 1, 2, 0, 2, 0, 0, 2, 0];
    for (let inning = 1; inning <= 9; inning += 1) {
      const awayCell = within(lineScore).getByTestId(`line-score-mlb-1-away-${inning}`);
      const homeCell = within(lineScore).getByTestId(`line-score-mlb-1-home-${inning}`);
      expect(awayCell).toHaveTextContent(String(awayRuns[inning - 1]));
      expect(homeCell).toHaveTextContent(String(homeRuns[inning - 1]));
      expect(homeCell).toHaveStyle({ color: lightPalette.text, fontVariant: ['tabular-nums'] });
    }

    // The top section is unchanged and still present above the line score.
    const row = screen.getByTestId('game-row-mlb-1');
    expect(within(row).getByText('Final')).toBeOnTheScreen();
    expect(within(row).getAllByText('MIA')).toHaveLength(2);
    expect(within(row).getAllByText('PHI')).toHaveLength(2);
    expect(
      screen.getByLabelText(
        'MIA at PHI, 0 to 7, Final, line score: MIA 0 0 0 0 0 0 0 0 0, PHI 0 1 2 0 2 0 0 2 0',
      ),
    ).toBeOnTheScreen();
  });

  it('renders all columns for extra-inning games (10-12)', async () => {
    const game = makeGame({
      id: 'mlb-extra',
      status: 'final',
      detail: 'Final/12',
      away: { abbr: 'NYY', score: 5 },
      home: { abbr: 'BOS', score: 6 },
      innings: {
        away: [0, 1, 0, 2, 0, 0, 0, 1, 0, 0, 1, 0],
        home: [1, 0, 0, 0, 2, 0, 0, 0, 0, 0, 0, 3],
      },
    });
    await render(<GameRow game={game} />);

    const lineScore = screen.getByTestId('line-score-mlb-extra');
    const header = within(lineScore).getByTestId('line-score-mlb-extra-header');
    expect(within(header).getAllByText(/^\d+$/)).toHaveLength(12);
    expect(within(header).getByText('10')).toBeOnTheScreen();
    expect(within(header).getByText('11')).toBeOnTheScreen();
    expect(within(header).getByText('12')).toBeOnTheScreen();
    expect(within(header).queryByText('13')).toBeNull();
    expect(within(lineScore).getByTestId('line-score-mlb-extra-away-11')).toHaveTextContent('1');
    expect(within(lineScore).getByTestId('line-score-mlb-extra-home-12')).toHaveTextContent('3');
    expect(within(lineScore).queryByText('–')).toBeNull();
  });

  it('pads differing array lengths with an en dash', async () => {
    const game = makeGame({
      id: 'mlb-pad',
      status: 'final',
      detail: 'Final',
      away: { abbr: 'MIA', score: 3 },
      home: { abbr: 'PHI', score: 3 },
      innings: { away: [1, 2], home: [0, 1, 2, 0] },
    });
    await render(<GameRow game={game} />);

    const lineScore = screen.getByTestId('line-score-mlb-pad');
    const header = within(lineScore).getByTestId('line-score-mlb-pad-header');
    expect(within(header).getAllByText(/^\d+$/)).toHaveLength(4);
    expect(within(lineScore).getByTestId('line-score-mlb-pad-away-1')).toHaveTextContent('1');
    expect(within(lineScore).getByTestId('line-score-mlb-pad-away-2')).toHaveTextContent('2');
    expect(within(lineScore).getByTestId('line-score-mlb-pad-away-3')).toHaveTextContent('–');
    expect(within(lineScore).getByTestId('line-score-mlb-pad-away-4')).toHaveTextContent('–');
    expect(within(lineScore).getByTestId('line-score-mlb-pad-home-3')).toHaveTextContent('2');
    expect(within(lineScore).getByTestId('line-score-mlb-pad-home-4')).toHaveTextContent('0');
    expect(screen.getByLabelText('MIA at PHI, 3 to 3, Final, line score: MIA 1 2 – –, PHI 0 1 2 0')).toBeOnTheScreen();
  });

  it.each([
    ['an NFL game without innings', { status: 'final' as const, detail: 'Final', away: { abbr: 'BAL', score: 24 }, home: { abbr: 'CIN', score: 27 } }],
    ['an MLB pre-game without innings', { status: 'pre' as const, detail: '7:05 PM', away: { abbr: 'MIA', score: 0 }, home: { abbr: 'PHI', score: 0 } }],
    ['a game with empty inning arrays', { status: 'final' as const, detail: 'Final', innings: { away: [], home: [] } }],
  ])('renders no line-score block for %s', async (_label, overrides) => {
    const game = makeGame({ id: 'no-innings', ...overrides });
    await render(<GameRow game={game} />);

    expect(screen.queryAllByTestId(/^line-score-/)).toHaveLength(0);
    expect(screen.queryByText('–')).toBeNull();
    expect(screen.getByTestId('game-row-no-innings')).toBeOnTheScreen();
    expect(screen.getByLabelText(getGameAccessibilityLabel(game))).toBeOnTheScreen();
  });

  it('keeps live styling and accessibility while showing a line score', async () => {
    const game = makeGame({
      id: 'mlb-live',
      status: 'live',
      detail: 'Top 7th',
      away: { abbr: 'MIA', score: 2 },
      home: { abbr: 'PHI', score: 4 },
      innings: {
        away: [1, 0, 1, 0, 0, 0, 0],
        home: [0, 2, 2, 0, 0, 0, 0],
      },
    });
    await render(<GameRow game={game} />);

    const row = screen.getByTestId('game-row-mlb-live');
    expect(within(row).getByTestId('live-indicator')).toBeOnTheScreen();
    expect(screen.getByText('Top 7th')).toHaveStyle({ color: lightPalette.live, fontWeight: '800' });
    expect(screen.getByTestId('line-score-mlb-live')).toBeOnTheScreen();
    expect(screen.getByTestId('line-score-mlb-live-home-3')).toHaveTextContent('2');
    expect(
      screen.getByLabelText(
        'MIA at PHI, 2 to 4, live, Top 7th, line score: MIA 1 0 1 0 0 0 0, PHI 0 2 2 0 0 0 0',
      ),
    ).toBeOnTheScreen();
    expect(screen.getAllByText('MIA')).toHaveLength(2);
    expect(screen.getAllByText('PHI')).toHaveLength(2);
    expect(screen.getAllByText('MIA')[0]).toHaveStyle({ fontWeight: '600' });
    expect(screen.getAllByText('PHI')[0]).toHaveStyle({ fontWeight: '800' });
  });

  it('keeps warning styling while showing a line score', async () => {
    const game = makeGame({
      id: 'mlb-warn',
      status: 'delayed',
      detail: 'Rain delay',
      away: { abbr: 'MIA', score: 3 },
      home: { abbr: 'PHI', score: 0 },
      innings: {
        away: [1, 0, 1, 1, 0, 0, 0, 0, 0],
        home: [0, 0, 0, 0, 0, 0, 0, 0, 0],
      },
    });
    await render(<GameRow game={game} />);

    const row = screen.getByTestId('game-row-mlb-warn');
    expect(within(row).getByText('Rain delay')).toHaveStyle({ color: lightPalette.warn });
    expect(screen.getByTestId('line-score-mlb-warn')).toBeOnTheScreen();
    expect(screen.getByTestId('line-score-mlb-warn-away-4')).toHaveTextContent('1');
    for (const abbr of screen.getAllByText('MIA')) {
      expect(abbr).toHaveStyle({ color: lightPalette.textSecondary });
    }
    expect(
      screen.getByLabelText(
        'MIA at PHI, 3 to 0, Rain delay, line score: MIA 1 0 1 1 0 0 0 0 0, PHI 0 0 0 0 0 0 0 0 0',
      ),
    ).toBeOnTheScreen();
  });
});

describe('GameRow NFL quarter line scores', () => {
  it('renders a 4-quarter table with header, values and final totals for a final game', async () => {
    const game = makeGame({
      id: 'nfl-q-final',
      status: 'final',
      detail: 'Final',
      away: { abbr: 'BAL', score: 10 },
      home: { abbr: 'BUF', score: 36 },
      quarters: {
        away: [7, 0, 3, 0],
        home: [10, 6, 7, 13],
      },
    });
    await render(<GameRow game={game} />);

    const table = screen.getByTestId('quarter-score-nfl-q-final');
    const header = within(table).getByTestId('quarter-score-nfl-q-final-header');
    for (const period of [1, 2, 3, 4]) {
      const cell = within(header).getByTestId(`quarter-score-nfl-q-final-period-${period}`);
      expect(cell).toHaveTextContent(String(period));
      expect(cell).toHaveStyle({ color: lightPalette.textTertiary, fontVariant: ['tabular-nums'] });
    }
    expect(within(header).getByTestId('quarter-score-nfl-q-final-final')).toHaveTextContent('F');

    const awayRow = within(table).getByTestId('quarter-score-nfl-q-final-away');
    const homeRow = within(table).getByTestId('quarter-score-nfl-q-final-home');
    expect(within(awayRow).getByText('BAL')).toBeOnTheScreen();
    expect(within(homeRow).getByText('BUF')).toBeOnTheScreen();

    const awayQuarters = [7, 0, 3, 0];
    const homeQuarters = [10, 6, 7, 13];
    for (let period = 1; period <= 4; period += 1) {
      expect(within(awayRow).getByTestId(`quarter-score-nfl-q-final-away-${period}`)).toHaveTextContent(
        String(awayQuarters[period - 1]),
      );
      expect(within(homeRow).getByTestId(`quarter-score-nfl-q-final-home-${period}`)).toHaveTextContent(
        String(homeQuarters[period - 1]),
      );
    }

    // Final totals come from the game scores and use the leader styling.
    const awayFinal = within(table).getByTestId('quarter-score-nfl-q-final-final-away');
    const homeFinal = within(table).getByTestId('quarter-score-nfl-q-final-final-home');
    expect(awayFinal).toHaveTextContent('10');
    expect(homeFinal).toHaveTextContent('36');
    expect(homeFinal).toHaveStyle({ fontWeight: '800', color: lightPalette.text });
    expect(awayFinal).toHaveStyle({ color: lightPalette.textSecondary });

    // The simple away/home team lines are replaced, not duplicated.
    expect(within(table).getAllByText('BAL')).toHaveLength(1);
    expect(within(table).getAllByText('BUF')).toHaveLength(1);
    expect(screen.getByText('Final')).toBeOnTheScreen();
    expect(
      screen.getByLabelText('BAL at BUF, 10 to 36, Final, quarters: BAL 7 0 3 0, BUF 10 6 7 13'),
    ).toBeOnTheScreen();
  });

  it('labels overtime periods (OT, 2OT) and pads differing lengths', async () => {
    const game = makeGame({
      id: 'nfl-q-ot',
      status: 'final',
      detail: 'Final/OT',
      away: { abbr: 'KC', score: 22 },
      home: { abbr: 'BUF', score: 19 },
      quarters: {
        away: [7, 0, 3, 9, 3, 0],
        home: [0, 10, 3, 6, 0],
      },
    });
    await render(<GameRow game={game} />);

    const header = screen.getByTestId('quarter-score-nfl-q-ot-header');
    expect(within(header).getByTestId('quarter-score-nfl-q-ot-period-4')).toHaveTextContent('4');
    expect(within(header).getByTestId('quarter-score-nfl-q-ot-period-5')).toHaveTextContent('OT');
    expect(within(header).getByTestId('quarter-score-nfl-q-ot-period-6')).toHaveTextContent('2OT');
    expect(within(header).getByTestId('quarter-score-nfl-q-ot-final')).toHaveTextContent('F');

    expect(screen.getByTestId('quarter-score-nfl-q-ot-home-5')).toHaveTextContent('0');
    expect(screen.getByTestId('quarter-score-nfl-q-ot-home-6')).toHaveTextContent('–');
    expect(screen.getByTestId('quarter-score-nfl-q-ot-away-6')).toHaveTextContent('0');
    expect(screen.getByTestId('quarter-score-nfl-q-ot-final-away')).toHaveTextContent('22');
    expect(screen.getByTestId('quarter-score-nfl-q-ot-final-home')).toHaveTextContent('19');
    expect(
      screen.getByLabelText(
        'KC at BUF, 22 to 19, Final/OT, quarters: KC 7 0 3 9 3 0, BUF 0 10 3 6 0 –',
      ),
    ).toBeOnTheScreen();
  });

  it('keeps live indicator and accent detail while showing quarters', async () => {
    const game = makeGame({
      id: 'nfl-q-live',
      status: 'live',
      detail: 'Q3 8:15',
      away: { abbr: 'KC', score: 10 },
      home: { abbr: 'BUF', score: 14 },
      quarters: {
        away: [7, 0, 3, 0],
        home: [7, 0, 0, 7],
      },
    });
    await render(<GameRow game={game} />);

    const row = screen.getByTestId('game-row-nfl-q-live');
    expect(within(row).getByTestId('live-indicator')).toBeOnTheScreen();
    expect(screen.getByText('Q3 8:15')).toHaveStyle({ color: lightPalette.live, fontWeight: '800' });
    expect(screen.getByTestId('quarter-score-nfl-q-live')).toBeOnTheScreen();
    expect(screen.getByTestId('quarter-score-nfl-q-live-home-4')).toHaveTextContent('7');
    expect(screen.getByTestId('quarter-score-nfl-q-live-final-home')).toHaveStyle({
      fontWeight: '800',
      color: lightPalette.text,
    });
    expect(screen.getByTestId('quarter-score-nfl-q-live-final-away')).toHaveStyle({
      color: lightPalette.textSecondary,
    });
    expect(
      screen.getByLabelText('KC at BUF, 10 to 14, live, Q3 8:15, quarters: KC 7 0 3 0, BUF 7 0 0 7'),
    ).toBeOnTheScreen();
  });

  it('gives warning statuses muted quarter tables without bolding a leader', async () => {
    const game = makeGame({
      id: 'nfl-q-warn',
      status: 'delayed',
      detail: 'Weather delay',
      away: { abbr: 'BAL', score: 3 },
      home: { abbr: 'CIN', score: 0 },
      quarters: {
        away: [3, 0, 0, 0],
        home: [0, 0, 0, 0],
      },
    });
    await render(<GameRow game={game} />);

    expect(screen.getByText('Weather delay')).toHaveStyle({ color: lightPalette.warn });
    const table = screen.getByTestId('quarter-score-nfl-q-warn');
    expect(within(table).getByText('BAL')).toHaveStyle({ color: lightPalette.textSecondary });
    expect(within(table).getByText('CIN')).toHaveStyle({ color: lightPalette.textSecondary });
    expect(within(table).getByTestId('quarter-score-nfl-q-warn-away-1')).toHaveStyle({
      color: lightPalette.textSecondary,
    });
    expect(within(table).getByTestId('quarter-score-nfl-q-warn-final-away')).toHaveStyle({
      fontWeight: '700',
      color: lightPalette.textSecondary,
    });
    expect(screen.queryByTestId('live-indicator')).toBeNull();
    expect(
      screen.getByLabelText(
        'BAL at CIN, 3 to 0, Weather delay, quarters: BAL 3 0 0 0, CIN 0 0 0 0',
      ),
    ).toBeOnTheScreen();
  });

  it('keeps the simple team layout for a pre NFL game without quarters', async () => {
    const game = makeGame({
      id: 'nfl-pre-simple',
      status: 'pre',
      detail: '8:20 PM',
      away: { abbr: 'SEA', score: 0 },
      home: { abbr: 'LAR', score: 0 },
    });
    await render(<GameRow game={game} />);

    expect(screen.queryAllByTestId(/^quarter-score-/)).toHaveLength(0);
    expect(screen.getByText('SEA')).toBeOnTheScreen();
    expect(screen.getByText('LAR')).toBeOnTheScreen();
    expect(screen.getByText('8:20 PM')).toBeOnTheScreen();
    expect(screen.getByLabelText('SEA at LAR, 8:20 PM')).toBeOnTheScreen();
  });

  it('does not render a quarter table for an MLB game with innings', async () => {
    const game = makeGame({
      id: 'mlb-no-quarters',
      status: 'final',
      detail: 'Final',
      away: { abbr: 'MIA', score: 0 },
      home: { abbr: 'PHI', score: 7 },
      innings: {
        away: [0, 0, 0, 0, 0, 0, 0, 0, 0],
        home: [0, 1, 2, 0, 2, 0, 0, 2, 0],
      },
    });
    await render(<GameRow game={game} />);

    expect(screen.getByTestId('line-score-mlb-no-quarters')).toBeOnTheScreen();
    expect(screen.queryAllByTestId(/^quarter-score-/)).toHaveLength(0);
    expect(screen.getAllByText('MIA')).toHaveLength(2);
    expect(screen.getAllByText('PHI')).toHaveLength(2);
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

  it('appends a line score summary when innings are present', () => {
    expect(
      getGameAccessibilityLabel(
        makeGame({
          id: 'mlb-line',
          status: 'final',
          detail: 'Final',
          away: { abbr: 'MIA', score: 0 },
          home: { abbr: 'PHI', score: 7 },
          innings: {
            away: [0, 0, 0, 0, 0, 0, 0, 0, 0],
            home: [0, 1, 2, 0, 2, 0, 0, 2, 0],
          },
        }),
      ),
    ).toBe('MIA at PHI, 0 to 7, Final, line score: MIA 0 0 0 0 0 0 0 0 0, PHI 0 1 2 0 2 0 0 2 0');

    expect(
      getGameAccessibilityLabel(
        makeGame({
          id: 'mlb-live-line',
          status: 'live',
          detail: 'Top 7th',
          away: { abbr: 'NYY', score: 2 },
          home: { abbr: 'BOS', score: 4 },
          innings: { away: [1, 0, 1], home: [0, 2, 2, 1] },
        }),
      ),
    ).toBe('NYY at BOS, 2 to 4, live, Top 7th, line score: NYY 1 0 1 –, BOS 0 2 2 1');
  });

  it('appends a quarters summary when quarters are present', () => {
    expect(
      getGameAccessibilityLabel(
        makeGame({
          id: 'nfl-quarters',
          status: 'final',
          detail: 'Final',
          away: { abbr: 'BAL', score: 10 },
          home: { abbr: 'BUF', score: 36 },
          quarters: { away: [7, 0, 3, 0], home: [10, 6, 7, 13] },
        }),
      ),
    ).toBe('BAL at BUF, 10 to 36, Final, quarters: BAL 7 0 3 0, BUF 10 6 7 13');

    expect(
      getGameAccessibilityLabel(
        makeGame({
          id: 'nfl-quarters-pad',
          status: 'live',
          detail: 'Q4 2:00',
          away: { abbr: 'KC', score: 10 },
          home: { abbr: 'BUF', score: 14 },
          quarters: { away: [7, 0, 3], home: [7, 0, 0, 7] },
        }),
      ),
    ).toBe('KC at BUF, 10 to 14, live, Q4 2:00, quarters: KC 7 0 3 –, BUF 7 0 0 7');
  });

  it('leaves labels unchanged when quarters are absent or empty', () => {
    expect(
      getGameAccessibilityLabel(
        makeGame({
          id: 'nfl-empty-quarters',
          status: 'final',
          detail: 'Final',
          away: { abbr: 'BAL', score: 24 },
          home: { abbr: 'CIN', score: 27 },
          quarters: { away: [], home: [] },
        }),
      ),
    ).toBe('BAL at CIN, 24 to 27, Final');
  });

  it('leaves labels unchanged when innings are absent or empty', () => {
    expect(
      getGameAccessibilityLabel(
        makeGame({
          id: 'nfl',
          status: 'final',
          detail: 'Final',
          away: { abbr: 'BAL', score: 24 },
          home: { abbr: 'CIN', score: 27 },
        }),
      ),
    ).toBe('BAL at CIN, 24 to 27, Final');
    expect(
      getGameAccessibilityLabel(
        makeGame({
          id: 'mlb-empty',
          status: 'final',
          detail: 'Final',
          away: { abbr: 'MIA', score: 0 },
          home: { abbr: 'PHI', score: 7 },
          innings: { away: [], home: [] },
        }),
      ),
    ).toBe('MIA at PHI, 0 to 7, Final');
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
