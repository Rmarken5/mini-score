import { useCallback, useMemo, useState } from 'react';
import {
  FlatList,
  Pressable,
  RefreshControl,
  StyleSheet,
  Text,
  View,
  type ListRenderItemInfo,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { ApiError } from '../api/client';
import type { Game, League } from '../api/types';
import { AppFooter } from '../components/AppFooter';
import {
  BoardEmpty,
  BoardError,
  BoardSkeleton,
  OfflineBanner,
  UpdatedAgo,
} from '../components/BoardState';
import { DatePickerModal } from '../components/DatePickerModal';
import { DateStrip } from '../components/DateStrip';
import { GameRow } from '../components/GameRow';
import { LeagueTabs } from '../components/LeagueTabs';
import {
  DATE_STRIP_DAYS_AFTER,
  DATE_STRIP_DAYS_BEFORE,
  TIP_URL,
  WEBSITE_URL,
} from '../config';
import { useScoreboard } from '../hooks/useScoreboard';
import {
  buildDateStrip,
  formatLongDate,
  formatMediumDate,
  todayInTimeZone,
} from '../lib/dates';
import { radius, spacing, usePalette } from '../theme';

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

/** Tiny calendar glyph drawn with Views, tinted from the active palette. */
function CalendarGlyph({ color }: { color: string }) {
  return (
    <View style={[styles.calendarGlyph, { borderColor: color }]}>
      <View style={[styles.calendarGlyphBar, { backgroundColor: color }]} />
      <View style={styles.calendarGlyphDots}>
        <View style={[styles.calendarGlyphDot, { backgroundColor: color }]} />
        <View style={[styles.calendarGlyphDot, { backgroundColor: color }]} />
        <View style={[styles.calendarGlyphDot, { backgroundColor: color }]} />
      </View>
    </View>
  );
}

/** Small downward chevron drawn with a rotated bordered View. */
function ChevronGlyph({ color }: { color: string }) {
  return <View style={[styles.chevronGlyph, { borderColor: color }]} />;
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
  // The strip is centered on `anchorDate`; picking from the calendar moves it
  // to the picked date, while strip chips only change `selectedDate`.
  const [anchorDate, setAnchorDate] = useState(today);
  const [pickerVisible, setPickerVisible] = useState(false);
  const [manualRefreshing, setManualRefreshing] = useState(false);

  const days = useMemo(
    () => buildDateStrip(anchorDate, DATE_STRIP_DAYS_BEFORE, DATE_STRIP_DAYS_AFTER, today),
    [anchorDate, today],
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

  const handleOpenPicker = useCallback(() => {
    setPickerVisible(true);
  }, []);

  const handleClosePicker = useCallback(() => {
    setPickerVisible(false);
  }, []);

  // Picking a day in the calendar (including its Today button) selects it and
  // re-centres the strip on it.
  const handlePickDate = useCallback((dateKey: string) => {
    setSelectedDate(dateKey);
    setAnchorDate(dateKey);
    setPickerVisible(false);
  }, []);

  const handleJumpToToday = useCallback(() => {
    setSelectedDate(today);
    setAnchorDate(today);
  }, [today]);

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
        <View style={styles.metaLeft}>
          <Pressable
            testID="open-date-picker"
            accessibilityRole="button"
            accessibilityLabel={`Change date, currently ${formatLongDate(selectedDate)}`}
            accessibilityHint="Opens a calendar to pick another date"
            onPress={handleOpenPicker}
            hitSlop={4}
            style={({ pressed }) => [styles.dateButton, pressed && styles.pressed]}
          >
            <CalendarGlyph color={palette.textSecondary} />
            <Text
              testID="selected-date-label"
              numberOfLines={1}
              style={[styles.metaDate, { color: palette.textSecondary }]}
            >
              {formatMediumDate(selectedDate, today)}
            </Text>
            <ChevronGlyph color={palette.textTertiary} />
          </Pressable>
          {selectedDate !== today ? (
            <Pressable
              testID="jump-to-today"
              accessibilityRole="button"
              accessibilityLabel="Jump to today"
              onPress={handleJumpToToday}
              hitSlop={7}
              style={({ pressed }) => [
                styles.todayPill,
                { backgroundColor: palette.accentSoft },
                pressed && styles.pressed,
              ]}
            >
              <Text style={[styles.todayPillText, { color: palette.accentText }]}>Today</Text>
            </Pressable>
          ) : null}
        </View>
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
            { paddingBottom: spacing.lg },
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
      <AppFooter websiteUrl={WEBSITE_URL} tipUrl={TIP_URL} bottomInset={insets.bottom} />
      <DatePickerModal
        visible={pickerVisible}
        selectedDate={selectedDate}
        today={today}
        onSelect={handlePickDate}
        onClose={handleClosePicker}
      />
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
    paddingBottom: spacing.xs,
    minHeight: 44,
  },
  metaLeft: {
    flexDirection: 'row',
    alignItems: 'center',
    flexShrink: 1,
    gap: spacing.sm,
  },
  dateButton: {
    flexDirection: 'row',
    alignItems: 'center',
    flexShrink: 1,
    minHeight: 44,
    gap: 6,
    borderRadius: radius.sm,
  },
  pressed: {
    opacity: 0.6,
  },
  metaDate: {
    fontSize: 13,
    fontWeight: '600',
    letterSpacing: 0.1,
    flexShrink: 1,
  },
  calendarGlyph: {
    width: 14,
    height: 14,
    borderWidth: 1.5,
    borderRadius: 3,
    overflow: 'hidden',
  },
  calendarGlyphBar: {
    height: 3.5,
    marginTop: 2.5,
  },
  calendarGlyphDots: {
    flexDirection: 'row',
    justifyContent: 'space-evenly',
    paddingHorizontal: 1.5,
    marginTop: 2.5,
  },
  calendarGlyphDot: {
    width: 2,
    height: 2,
    borderRadius: 1,
  },
  chevronGlyph: {
    width: 5,
    height: 5,
    borderRightWidth: 1.5,
    borderBottomWidth: 1.5,
    transform: [{ rotate: '45deg' }],
    marginTop: -3,
  },
  todayPill: {
    height: 30,
    paddingHorizontal: spacing.md,
    borderRadius: radius.pill,
    alignItems: 'center',
    justifyContent: 'center',
  },
  todayPillText: {
    fontSize: 12,
    fontWeight: '700',
    letterSpacing: 0.2,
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
