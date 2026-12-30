import { StyleSheet, Text, View } from 'react-native';

import type { Game, GameStatus, TeamScore } from '../api/types';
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

/**
 * Screen-reader summary, e.g. "BAL at CIN, 0 to 0, Final" or
 * "BAL at CIN, 0 to 0, live, Q3 8:15". Pre-game rows omit scores because they
 * are not displayed.
 */
export function getGameAccessibilityLabel(game: Game): string {
  const { away, home, status } = game;
  const detail = game.detail.trim() || FALLBACK_DETAIL[status];
  const matchup = `${away.abbr} at ${home.abbr}`;
  if (status === 'pre') {
    return `${matchup}, ${detail}`;
  }
  const score = `${away.score} to ${home.score}`;
  if (status === 'live') {
    return `${matchup}, ${score}, live, ${detail}`;
  }
  return `${matchup}, ${score}, ${detail}`;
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
      <View style={[styles.strip, { backgroundColor: stripColor }]} />
      <View style={styles.teams}>
        {renderTeam('away', away)}
        {renderTeam('home', home)}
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
  );
}

const styles = StyleSheet.create({
  card: {
    flexDirection: 'row',
    alignItems: 'stretch',
    borderRadius: radius.lg,
    borderWidth: StyleSheet.hairlineWidth,
    paddingVertical: spacing.md,
    paddingLeft: spacing.lg,
    paddingRight: spacing.md,
    marginBottom: spacing.sm,
    minHeight: 76,
    overflow: 'hidden',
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
});
