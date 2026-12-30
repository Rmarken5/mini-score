import { useCallback, useMemo, useState } from 'react';
import {
  FlatList,
  RefreshControl,
  StyleSheet,
  Text,
  View,
  type ListRenderItemInfo,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { ApiError } from '../api/client';
import type { Game, League } from '../api/types';
import {
  BoardEmpty,
  BoardError,
  BoardSkeleton,
  OfflineBanner,
  UpdatedAgo,
} from '../components/BoardState';
import { DateStrip } from '../components/DateStrip';
import { GameRow } from '../components/GameRow';
import { LeagueTabs } from '../components/LeagueTabs';
import { DATE_STRIP_DAYS_AFTER, DATE_STRIP_DAYS_BEFORE } from '../config';
import { useScoreboard } from '../hooks/useScoreboard';
import { buildDateStrip, formatMediumDate, todayInTimeZone } from '../lib/dates';
import { spacing, usePalette } from '../theme';

const keyExtractor = (game: Game): string => game.id;

function renderGame({ item }: ListRenderItemInfo<Game>) {
  return <GameRow game={item} />;
}

function friendlyError(error: Error | null): string {
  if (error instanceof ApiError) {
    return error.message;
  }
  return 'Something went wrong while loading scores. Please try again.';
}

/**
 * The one and only screen: wordmark header, NFL | MLB tabs, a 15-day strip,
 * and the list of games for the selected league and date.
 */
export function ScoreboardScreen() {
  const palette = usePalette();
  const insets = useSafeAreaInsets();

  const [league, setLeague] = useState<League>('nfl');
  // "Today" in America/New_York is captured when the screen mounts.
  const [today] = useState(() => todayInTimeZone());
  const [selectedDate, setSelectedDate] = useState(today);
  const [manualRefreshing, setManualRefreshing] = useState(false);

  const days = useMemo(
    () => buildDateStrip(today, DATE_STRIP_DAYS_BEFORE, DATE_STRIP_DAYS_AFTER),
    [today],
  );

  const { board, snapshot, isFetching, isError, error, refetch } = useScoreboard(
    league,
    selectedDate,
  );

  const games = board?.games ?? [];
  const hasData = snapshot !== undefined;

  const showSkeleton = !hasData && !isError;
  const showErrorState = !hasData && isError;
  const showOfflineBanner = hasData && isError;

  const handleRetry = useCallback(() => {
    void refetch();
  }, [refetch]);

  const handleRefresh = useCallback(async () => {
    setManualRefreshing(true);
    try {
      await refetch();
    } finally {
      setManualRefreshing(false);
    }
  }, [refetch]);

  return (
    <View
      style={[
        styles.root,
        {
          backgroundColor: palette.background,
          paddingTop: insets.top,
          paddingLeft: insets.left,
          paddingRight: insets.right,
        },
      ]}
    >
      <View style={styles.header}>
        <View style={styles.brand}>
          <View style={[styles.brandMark, { backgroundColor: palette.accent }]} />
          <Text accessibilityRole="header" style={[styles.wordmark, { color: palette.text }]}>
            mini-score
          </Text>
        </View>
        <Text style={[styles.tagline, { color: palette.textTertiary }]}>just scores</Text>
      </View>

      <View style={styles.tabsWrap}>
        <LeagueTabs value={league} onChange={setLeague} />
      </View>

      <DateStrip days={days} selectedDate={selectedDate} onSelect={setSelectedDate} />

      <View style={styles.metaRow}>
        <Text testID="selected-date-label" style={[styles.metaDate, { color: palette.textSecondary }]}>
          {formatMediumDate(selectedDate)}
        </Text>
        {hasData ? <UpdatedAgo savedAt={snapshot.savedAt} /> : null}
      </View>

      {showSkeleton ? (
        <View style={[styles.content, styles.contentPadded]}>
          <BoardSkeleton />
        </View>
      ) : showErrorState ? (
        <View style={[styles.content, styles.contentPadded]}>
          <BoardError message={friendlyError(error)} onRetry={handleRetry} isRetrying={isFetching} />
        </View>
      ) : (
        <FlatList
          testID="board-list"
          data={games}
          keyExtractor={keyExtractor}
          renderItem={renderGame}
          showsVerticalScrollIndicator={false}
          contentContainerStyle={[
            styles.listContent,
            { paddingBottom: insets.bottom + spacing.xl },
            games.length === 0 && styles.listContentEmpty,
          ]}
          ListHeaderComponent={showOfflineBanner ? <OfflineBanner /> : undefined}
          ListEmptyComponent={hasData ? <BoardEmpty /> : undefined}
          refreshControl={
            <RefreshControl
              testID="board-refresh"
              refreshing={manualRefreshing}
              onRefresh={handleRefresh}
              tintColor={palette.textSecondary}
              colors={[palette.accent]}
              progressBackgroundColor={palette.surface}
            />
          }
        />
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  root: {
    flex: 1,
  },
  header: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingHorizontal: spacing.lg,
    paddingTop: spacing.md,
    paddingBottom: spacing.md,
  },
  brand: {
    flexDirection: 'row',
    alignItems: 'center',
  },
  brandMark: {
    width: 10,
    height: 10,
    borderRadius: 3,
    marginRight: spacing.sm,
  },
  wordmark: {
    fontSize: 21,
    fontWeight: '800',
    letterSpacing: -0.4,
  },
  tagline: {
    fontSize: 12,
    fontWeight: '500',
    letterSpacing: 0.2,
  },
  tabsWrap: {
    paddingHorizontal: spacing.lg,
    marginBottom: spacing.xs,
  },
  metaRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingHorizontal: spacing.lg,
    paddingTop: spacing.xs,
    paddingBottom: spacing.sm,
    minHeight: 32,
  },
  metaDate: {
    fontSize: 13,
    fontWeight: '600',
    letterSpacing: 0.1,
  },
  content: {
    flex: 1,
  },
  contentPadded: {
    paddingHorizontal: spacing.lg,
  },
  listContent: {
    paddingHorizontal: spacing.lg,
    paddingTop: spacing.xs,
  },
  listContentEmpty: {
    flexGrow: 1,
  },
});
