import { StyleSheet, Text, View } from 'react-native';

import type { Game, GameStatus, PeriodScores, TeamScore } from '../api/types';
import { radius, spacing, usePalette } from '../theme';

const FALLBACK_DETAIL: Record<GameStatus, string> = {
  pre: 'Scheduled',
  live: 'Live',
  final: 'Final',
  delayed: 'Delayed',
  postponed: 'Postponed',
  canceled: 'Canceled',
};

export function isWarningStatus(status: GameStatus): boolean {
  return status === 'delayed' || status === 'postponed' || status === 'canceled';
}

function formatPeriodValue(scores: number[], index: number): string {
  const value = scores[index];
  return typeof value === 'number' && Number.isFinite(value) ? String(value) : '–';
}

/** Period column label: 1-4 for regulation, OT / 2OT / ... for overtime. */
function periodLabel(period: number): string {
  if (period <= 4) {
    return String(period);
  }
  return period === 5 ? 'OT' : `${period - 4}OT`;
}

function periodSummary(game: Game, scores: PeriodScores, prefix: string): string | null {
  const periodCount = Math.max(scores.away.length, scores.home.length);
  if (periodCount === 0) {
    return null;
  }
  const formatRow = (values: number[]) =>
    Array.from({ length: periodCount }, (_, index) => formatPeriodValue(values, index)).join(' ');
  return `${prefix}: ${game.away.abbr} ${formatRow(scores.away)}, ${game.home.abbr} ${formatRow(scores.home)}`;
}

function lineScoreSummary(game: Game): string | null {
  if (game.quarters) {
    const quarterSummary = periodSummary(game, game.quarters, 'quarters');
    if (quarterSummary) {
      return quarterSummary;
    }
  }
  if (!game.innings) {
    return null;
  }
  return periodSummary(game, game.innings, 'line score');
}

/**
 * Screen-reader summary, e.g. "BAL at CIN, 0 to 0, Final" or
 * "BAL at CIN, 0 to 0, live, Q3 8:15". Pre-game rows omit scores because they
 * are not displayed. Games with an inning or quarter line score append a
 * readable summary.
 */
export function getGameAccessibilityLabel(game: Game): string {
  const { away, home, status } = game;
  const detail = game.detail.trim() || FALLBACK_DETAIL[status];
  const matchup = `${away.abbr} at ${home.abbr}`;
  let label: string;
  if (status === 'pre') {
    label = `${matchup}, ${detail}`;
  } else {
    const score = `${away.score} to ${home.score}`;
    if (status === 'live') {
      label = `${matchup}, ${score}, live, ${detail}`;
    } else {
      label = `${matchup}, ${score}, ${detail}`;
    }
  }
  const lineScore = lineScoreSummary(game);
  return lineScore ? `${label}, ${lineScore}` : label;
}

interface GameRowProps {
  game: Game;
}

/**
 * One dense scoreboard row: away/home abbreviations and scores on the left,
 * status `detail` on the right. Scores are hidden for pre games, the leading
 * score is bold for live/final games, live games get a red accent, and
 * delayed/postponed/canceled games get an amber, muted treatment.
 */
export function GameRow({ game }: GameRowProps) {
  const palette = usePalette();
  const { away, home, status } = game;
  const detail = game.detail.trim() || FALLBACK_DETAIL[status];

  const isPre = status === 'pre';
  const isLive = status === 'live';
  const isFinal = status === 'final';
  const isWarn = isWarningStatus(status);
  const showScores = !isPre;

  const awayLeads = (isLive || isFinal) && away.score > home.score;
  const homeLeads = (isLive || isFinal) && home.score > away.score;

  const stripColor = isLive
    ? palette.live
    : isWarn
      ? palette.warn
      : isFinal
        ? palette.accent
        : 'transparent';

  const detailColor = isLive
    ? palette.live
    : isWarn
      ? palette.warn
      : isFinal
        ? palette.text
        : palette.textSecondary;

  const innings = game.innings;
  const inningCount = innings ? Math.max(innings.away.length, innings.home.length) : 0;
  const hasLineScore = innings !== undefined && inningCount > 0;
  const inningNumbers = Array.from({ length: inningCount }, (_, index) => index + 1);

  const lineScoreTeamColor = isWarn ? palette.textSecondary : palette.text;
  const lineScoreRunColor = isWarn ? palette.textSecondary : palette.text;

  const quarters = game.quarters;
  const quarterCount = quarters ? Math.max(quarters.away.length, quarters.home.length) : 0;
  const hasQuarters = quarters !== undefined && quarterCount > 0;
  const periodNumbers = Array.from({ length: quarterCount }, (_, index) => index + 1);

  const renderQuarterTeamRow = (side: 'away' | 'home', team: TeamScore, scores: number[]) => {
    const leads = side === 'away' ? awayLeads : homeLeads;
    const trails = side === 'away' ? homeLeads : awayLeads;
    const abbrColor = isWarn ? palette.textSecondary : palette.text;
    const runColor = isWarn ? palette.textSecondary : palette.text;
    const finalColor = isWarn || trails ? palette.textSecondary : palette.text;

    return (
      <View testID={`quarter-score-${game.id}-${side}`} style={styles.quarterRow}>
        <Text
          numberOfLines={1}
          maxFontSizeMultiplier={1.2}
          style={[styles.quarterTeam, { color: abbrColor }, leads && styles.leader]}
        >
          {team.abbr}
        </Text>
        {periodNumbers.map((period, index) => (
          <Text
            key={period}
            testID={`quarter-score-${game.id}-${side}-${period}`}
            maxFontSizeMultiplier={1.2}
            style={[styles.quarterRun, { color: runColor }]}
          >
            {formatPeriodValue(scores, index)}
          </Text>
        ))}
        <Text
          testID={`quarter-score-${game.id}-final-${side}`}
          maxFontSizeMultiplier={1.2}
          style={[styles.quarterFinal, { color: finalColor }, leads && styles.leader]}
        >
          {team.score}
        </Text>
      </View>
    );
  };

  const renderInningRow = (side: 'away' | 'home', team: TeamScore, runs: number[]) => (
    <View testID={`line-score-${game.id}-${side}`} style={styles.lineScoreRow}>
      <Text
        numberOfLines={1}
        maxFontSizeMultiplier={1.2}
        style={[styles.lineScoreTeam, { color: lineScoreTeamColor }]}
      >
        {team.abbr}
      </Text>
      {inningNumbers.map((inning, index) => (
        <Text
          key={inning}
          testID={`line-score-${game.id}-${side}-${inning}`}
          maxFontSizeMultiplier={1.2}
          style={[styles.lineScoreRun, { color: lineScoreRunColor }]}
        >
          {formatPeriodValue(runs, index)}
        </Text>
      ))}
    </View>
  );

  const renderTeam = (side: 'away' | 'home', team: TeamScore) => {
    const leads = side === 'away' ? awayLeads : homeLeads;
    const trails = side === 'away' ? homeLeads : awayLeads;
    const abbrColor = isWarn ? palette.textSecondary : palette.text;
    const scoreColor = isWarn || trails ? palette.textSecondary : palette.text;

    return (
      <View style={styles.teamLine}>
        <Text
          numberOfLines={1}
          maxFontSizeMultiplier={1.3}
          style={[styles.abbr, { color: abbrColor }, leads && styles.leader]}
        >
          {team.abbr}
        </Text>
        <View style={styles.scoreCell}>
          {showScores ? (
            <Text
              maxFontSizeMultiplier={1.2}
              style={[styles.score, { color: scoreColor }, leads && styles.leader]}
            >
              {team.score}
            </Text>
          ) : null}
        </View>
      </View>
    );
  };

  return (
    <View
      testID={`game-row-${game.id}`}
      accessible
      accessibilityLabel={getGameAccessibilityLabel(game)}
      style={[
        styles.card,
        { backgroundColor: palette.surface, borderColor: palette.border },
        isWarn && { backgroundColor: palette.surfaceMuted },
      ]}
    >
      <View style={styles.topRow}>
        <View style={[styles.strip, { backgroundColor: stripColor }]} />
        <View style={styles.teams}>
          {hasQuarters && quarters ? (
            <View testID={`quarter-score-${game.id}`} style={styles.quarterScore}>
              <View
                testID={`quarter-score-${game.id}-header`}
                style={[styles.quarterRow, styles.quarterHeaderRow]}
              >
                <View style={styles.quarterTeamSpacer} />
                {periodNumbers.map((period) => (
                  <Text
                    key={period}
                    testID={`quarter-score-${game.id}-period-${period}`}
                    maxFontSizeMultiplier={1.2}
                    style={[styles.quarterHeaderCell, { color: palette.textTertiary }]}
                  >
                    {periodLabel(period)}
                  </Text>
                ))}
                <Text
                  testID={`quarter-score-${game.id}-final`}
                  maxFontSizeMultiplier={1.2}
                  style={[styles.quarterHeaderCell, { color: palette.textTertiary }]}
                >
                  F
                </Text>
              </View>
              {renderQuarterTeamRow('away', away, quarters.away)}
              {renderQuarterTeamRow('home', home, quarters.home)}
            </View>
          ) : (
            <>
              {renderTeam('away', away)}
              {renderTeam('home', home)}
            </>
          )}
        </View>
        <View style={[styles.statusColumn, { borderLeftColor: palette.divider }]}>
          <View style={styles.detailRow}>
            {isLive ? <View testID="live-indicator" style={[styles.liveDot, { backgroundColor: palette.live }]} /> : null}
            <Text
              numberOfLines={2}
              maxFontSizeMultiplier={1.3}
              style={[
                styles.detail,
                { color: detailColor },
                isLive && styles.detailLive,
                isWarn && styles.detailWarn,
              ]}
            >
              {detail}
            </Text>
          </View>
        </View>
      </View>
      {hasLineScore && innings ? (
        <View
          testID={`line-score-${game.id}`}
          style={[styles.lineScore, { borderTopColor: palette.divider }]}
        >
          <View
            testID={`line-score-${game.id}-header`}
            style={[styles.lineScoreRow, styles.lineScoreHeader]}
          >
            <View style={styles.lineScoreTeamSpacer} />
            {inningNumbers.map((inning) => (
              <Text
                key={inning}
                testID={`line-score-${game.id}-inning-${inning}`}
                maxFontSizeMultiplier={1.2}
                style={[styles.inningNumber, { color: palette.textTertiary }]}
              >
                {inning}
              </Text>
            ))}
          </View>
          {renderInningRow('away', away, innings.away)}
          {renderInningRow('home', home, innings.home)}
        </View>
      ) : null}
    </View>
  );
}

const LINE_SCORE_LABEL_WIDTH = 38;
const QUARTER_LABEL_WIDTH = 40;

const styles = StyleSheet.create({
  card: {
    borderRadius: radius.lg,
    borderWidth: StyleSheet.hairlineWidth,
    marginBottom: spacing.sm,
    overflow: 'hidden',
  },
  topRow: {
    flexDirection: 'row',
    alignItems: 'stretch',
    paddingVertical: spacing.md,
    paddingLeft: spacing.lg,
    paddingRight: spacing.md,
    minHeight: 76,
  },
  strip: {
    position: 'absolute',
    left: 0,
    top: spacing.md,
    bottom: spacing.md,
    width: 3,
    borderTopRightRadius: 3,
    borderBottomRightRadius: 3,
  },
  teams: {
    flex: 1,
    justifyContent: 'center',
  },
  teamLine: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    minHeight: 26,
  },
  abbr: {
    fontSize: 16,
    fontWeight: '600',
    letterSpacing: 0.4,
  },
  scoreCell: {
    width: 44,
    alignItems: 'flex-end',
    justifyContent: 'center',
  },
  score: {
    fontSize: 18,
    fontWeight: '600',
    fontVariant: ['tabular-nums'],
    textAlign: 'right',
  },
  leader: {
    fontWeight: '800',
  },
  statusColumn: {
    width: 92,
    marginLeft: spacing.md,
    paddingLeft: spacing.md,
    borderLeftWidth: StyleSheet.hairlineWidth,
    justifyContent: 'center',
    alignItems: 'center',
  },
  detailRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
  },
  liveDot: {
    width: 6,
    height: 6,
    borderRadius: 3,
    marginRight: 5,
  },
  detail: {
    fontSize: 13,
    fontWeight: '600',
    textAlign: 'center',
    fontVariant: ['tabular-nums'],
    flexShrink: 1,
  },
  detailLive: {
    fontWeight: '800',
  },
  detailWarn: {
    fontWeight: '700',
  },
  lineScore: {
    borderTopWidth: StyleSheet.hairlineWidth,
    paddingTop: 6,
    paddingBottom: 7,
    paddingLeft: spacing.lg,
    paddingRight: spacing.md,
  },
  lineScoreRow: {
    flexDirection: 'row',
    alignItems: 'center',
  },
  lineScoreHeader: {
    marginBottom: 2,
  },
  lineScoreTeamSpacer: {
    width: LINE_SCORE_LABEL_WIDTH,
  },
  lineScoreTeam: {
    width: LINE_SCORE_LABEL_WIDTH,
    fontSize: 11,
    fontWeight: '700',
    letterSpacing: 0.3,
    lineHeight: 15,
  },
  inningNumber: {
    flex: 1,
    textAlign: 'center',
    fontSize: 10,
    fontWeight: '700',
    fontVariant: ['tabular-nums'],
    lineHeight: 12,
  },
  lineScoreRun: {
    flex: 1,
    textAlign: 'center',
    fontSize: 12,
    fontWeight: '500',
    fontVariant: ['tabular-nums'],
    lineHeight: 15,
  },
  quarterScore: {
    justifyContent: 'center',
  },
  quarterRow: {
    flexDirection: 'row',
    alignItems: 'center',
    minHeight: 18,
  },
  quarterHeaderRow: {
    marginBottom: 1,
  },
  quarterTeamSpacer: {
    width: QUARTER_LABEL_WIDTH,
  },
  quarterTeam: {
    width: QUARTER_LABEL_WIDTH,
    fontSize: 12,
    fontWeight: '700',
    letterSpacing: 0.3,
    lineHeight: 16,
  },
  quarterHeaderCell: {
    flex: 1,
    textAlign: 'center',
    fontSize: 10,
    fontWeight: '700',
    fontVariant: ['tabular-nums'],
    lineHeight: 12,
  },
  quarterRun: {
    flex: 1,
    textAlign: 'center',
    fontSize: 12,
    fontWeight: '500',
    fontVariant: ['tabular-nums'],
    lineHeight: 16,
  },
  quarterFinal: {
    flex: 1,
    textAlign: 'center',
    fontSize: 13,
    fontWeight: '700',
    fontVariant: ['tabular-nums'],
    lineHeight: 16,
  },
});
