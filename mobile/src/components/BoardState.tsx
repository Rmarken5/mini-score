import { Pressable, StyleSheet, Text, View } from 'react-native';

import { useNow } from '../hooks/useNow';
import { formatUpdatedAgo } from '../lib/dates';
import { radius, spacing, usePalette } from '../theme';

const SKELETON_ROWS = [0, 1, 2, 3, 4];

/** Static placeholder cards shown only when there is no cached snapshot yet. */
export function BoardSkeleton() {
  const palette = usePalette();

  return (
    <View testID="board-loading" accessible accessibilityRole="progressbar" accessibilityLabel="Loading scores">
      {SKELETON_ROWS.map((row) => (
        <View
          key={row}
          style={[styles.skeletonCard, { backgroundColor: palette.surface, borderColor: palette.border }]}
        >
          <View style={styles.skeletonTeams}>
            <View style={[styles.skeletonBar, { width: '36%', backgroundColor: palette.skeleton }]} />
            <View style={[styles.skeletonBar, { width: '28%', backgroundColor: palette.skeleton }]} />
          </View>
          <View style={[styles.skeletonBar, styles.skeletonDetail, { backgroundColor: palette.skeletonHighlight }]} />
        </View>
      ))}
    </View>
  );
}

interface BoardErrorProps {
  message: string;
  onRetry: () => void;
  isRetrying?: boolean;
}

/** Full-screen error for an initial load failure (no cached scores to show). */
export function BoardError({ message, onRetry, isRetrying = false }: BoardErrorProps) {
  const palette = usePalette();

  return (
    <View testID="board-error" style={styles.state}>
      <View style={[styles.stateBadge, { backgroundColor: palette.dangerSoft }]}>
        <Text style={[styles.stateBadgeText, { color: palette.danger }]}>!</Text>
      </View>
      <Text style={[styles.stateTitle, { color: palette.text }]}>{"Couldn't load scores"}</Text>
      <Text style={[styles.stateBody, { color: palette.textSecondary }]}>{message}</Text>
      <Pressable
        testID="retry-button"
        accessibilityRole="button"
        accessibilityLabel="Retry"
        accessibilityState={{ disabled: isRetrying, busy: isRetrying }}
        disabled={isRetrying}
        onPress={onRetry}
        style={({ pressed }) => [
          styles.retryButton,
          { backgroundColor: palette.accent, opacity: pressed || isRetrying ? 0.7 : 1 },
        ]}
      >
        <Text style={[styles.retryLabel, { color: palette.onAccent }]}>
          {isRetrying ? 'Retrying…' : 'Retry'}
        </Text>
      </Pressable>
    </View>
  );
}

/** Shown when the selected league/date has no games. */
export function BoardEmpty() {
  const palette = usePalette();

  return (
    <View testID="board-empty" style={styles.state}>
      <Text style={[styles.stateTitle, { color: palette.text }]}>No games on this date</Text>
      <Text style={[styles.stateBody, { color: palette.textSecondary }]}>
        Try another day on the strip above.
      </Text>
    </View>
  );
}

/** Inline warning shown above cached scores when a refresh fails. */
export function OfflineBanner() {
  const palette = usePalette();

  return (
    <View
      testID="offline-banner"
      accessibilityRole="alert"
      style={[styles.banner, { backgroundColor: palette.warnSoft, borderColor: palette.warn }]}
    >
      <View style={[styles.bannerDot, { backgroundColor: palette.warn }]} />
      <Text style={[styles.bannerText, { color: palette.warn }]}>Offline — showing cached scores</Text>
    </View>
  );
}

interface UpdatedAgoProps {
  savedAt: number | null;
}

/**
 * "Updated Xs ago" label. Lives in its own component so the 15s clock tick does
 * not re-render the game list.
 */
export function UpdatedAgo({ savedAt }: UpdatedAgoProps) {
  const palette = usePalette();
  const now = useNow();
  const label = formatUpdatedAgo(savedAt, now);

  if (!label) {
    return null;
  }

  return (
    <Text testID="updated-ago" style={[styles.updated, { color: palette.textTertiary }]}>
      {label}
    </Text>
  );
}

const styles = StyleSheet.create({
  skeletonCard: {
    flexDirection: 'row',
    alignItems: 'center',
    borderRadius: radius.lg,
    borderWidth: StyleSheet.hairlineWidth,
    paddingVertical: spacing.lg,
    paddingHorizontal: spacing.lg,
    marginBottom: spacing.sm,
    minHeight: 76,
  },
  skeletonTeams: {
    flex: 1,
    gap: spacing.sm,
  },
  skeletonBar: {
    height: 12,
    borderRadius: 6,
  },
  skeletonDetail: {
    width: 56,
  },
  state: {
    flex: 1,
    alignItems: 'center',
    justifyContent: 'center',
    paddingHorizontal: spacing.xl,
    paddingBottom: spacing.xxl,
  },
  stateBadge: {
    width: 40,
    height: 40,
    borderRadius: 20,
    alignItems: 'center',
    justifyContent: 'center',
    marginBottom: spacing.md,
  },
  stateBadgeText: {
    fontSize: 20,
    fontWeight: '800',
  },
  stateTitle: {
    fontSize: 18,
    fontWeight: '700',
    textAlign: 'center',
    marginBottom: spacing.xs,
  },
  stateBody: {
    fontSize: 14,
    lineHeight: 20,
    textAlign: 'center',
    maxWidth: 300,
  },
  retryButton: {
    marginTop: spacing.lg,
    borderRadius: radius.pill,
    paddingHorizontal: spacing.xl,
    minHeight: 44,
    alignItems: 'center',
    justifyContent: 'center',
  },
  retryLabel: {
    fontSize: 15,
    fontWeight: '700',
  },
  banner: {
    flexDirection: 'row',
    alignItems: 'center',
    borderRadius: radius.md,
    borderWidth: StyleSheet.hairlineWidth,
    paddingVertical: spacing.sm,
    paddingHorizontal: spacing.md,
    marginBottom: spacing.sm,
  },
  bannerDot: {
    width: 6,
    height: 6,
    borderRadius: 3,
    marginRight: spacing.sm,
  },
  bannerText: {
    fontSize: 13,
    fontWeight: '600',
    flexShrink: 1,
  },
  updated: {
    fontSize: 12,
    fontVariant: ['tabular-nums'],
  },
});
