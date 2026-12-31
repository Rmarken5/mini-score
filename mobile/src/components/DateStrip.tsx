import { useCallback, useEffect, useRef } from 'react';
import {
  Pressable,
  ScrollView,
  StyleSheet,
  Text,
  View,
  useWindowDimensions,
  type ScrollViewInstance,
} from 'react-native';

import type { DateStripDay } from '../lib/dates';
import { radius, spacing, usePalette } from '../theme';

export const DATE_CHIP_WIDTH = 48;
export const DATE_CHIP_GAP = 8;
/** Horizontal distance from one chip's left edge to the next. */
export const DATE_CHIP_STRIDE = DATE_CHIP_WIDTH + DATE_CHIP_GAP;

interface DateStripProps {
  days: DateStripDay[];
  selectedDate: string;
  onSelect: (dateKey: string) => void;
}

/** Index of the chip the strip centres on: the selected day, else today. */
export function stripCenterIndex(days: DateStripDay[], selectedDate: string): number {
  const selectedIndex = days.findIndex((day) => day.key === selectedDate);
  return selectedIndex >= 0 ? selectedIndex : days.findIndex((day) => day.isToday);
}

/**
 * Horizontally scrollable strip of days. The list is padded on both sides so
 * that scrolling to `index * DATE_CHIP_STRIDE` centres that chip without
 * animation. The strip centres on the selected day on first layout and
 * whenever the window of days changes (e.g. after picking a date in the
 * calendar); pressing chips inside the same window never scrolls.
 */
export function DateStrip({ days, selectedDate, onSelect }: DateStripProps) {
  const palette = usePalette();
  const { width } = useWindowDimensions();
  const scrollRef = useRef<ScrollViewInstance>(null);
  const hasCentered = useRef(false);
  const windowKeyRef = useRef<string | null>(null);

  const firstKey = days[0]?.key ?? '';
  const targetIndex = stripCenterIndex(days, selectedDate);
  const sidePadding = Math.max(spacing.lg, (width - DATE_CHIP_WIDTH) / 2);

  const centerOnTarget = useCallback(() => {
    if (hasCentered.current || targetIndex < 0) {
      return;
    }
    hasCentered.current = true;
    scrollRef.current?.scrollTo?.({ x: targetIndex * DATE_CHIP_STRIDE, animated: false });
  }, [targetIndex]);

  // The first window is centred by the layout/content-size callbacks, exactly
  // as before. A later window (e.g. after picking a date in the calendar) keeps
  // the same content width, so it is re-centred here once the new chips have
  // committed. Pressing chips inside the same window leaves the window key
  // unchanged and never scrolls.
  useEffect(() => {
    if (windowKeyRef.current === null) {
      windowKeyRef.current = firstKey;
      return;
    }
    if (windowKeyRef.current === firstKey) {
      return;
    }
    windowKeyRef.current = firstKey;
    hasCentered.current = false;
    centerOnTarget();
  }, [firstKey, centerOnTarget]);

  return (
    <ScrollView
      ref={scrollRef}
      horizontal
      style={styles.scroll}
      showsHorizontalScrollIndicator={false}
      onLayout={centerOnTarget}
      onContentSizeChange={centerOnTarget}
      contentContainerStyle={{ paddingHorizontal: sidePadding, paddingVertical: spacing.xs }}
      accessibilityLabel="Dates"
    >
      {days.map((day) => {
        const selected = day.key === selectedDate;
        const topLabel = day.isToday ? 'Today' : day.weekdayShort;
        const topColor = selected ? palette.onAccent : day.isToday ? palette.accentText : palette.textTertiary;
        const dotColor = day.isToday ? (selected ? palette.onAccent : palette.accentText) : 'transparent';

        return (
          <Pressable
            key={day.key}
            testID={`date-chip-${day.key}`}
            accessibilityRole="button"
            accessibilityLabel={day.accessibilityLabel}
            accessibilityHint="Shows scores for this date"
            accessibilityState={{ selected }}
            onPress={() => onSelect(day.key)}
            style={({ pressed }) => [
              styles.chip,
              selected && { backgroundColor: palette.accent },
              pressed && styles.pressed,
            ]}
          >
            <Text
              numberOfLines={1}
              maxFontSizeMultiplier={1.2}
              style={[styles.weekday, { color: topColor }, day.isToday && styles.todayLabel]}
            >
              {topLabel}
            </Text>
            <Text
              maxFontSizeMultiplier={1.2}
              style={[styles.dayNumber, { color: selected ? palette.onAccent : palette.text }]}
            >
              {day.dayOfMonth}
            </Text>
            <View style={[styles.dot, { backgroundColor: dotColor }]} />
          </Pressable>
        );
      })}
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  // ScrollView's base style is flexGrow: 1; without this the strip absorbs
  // leftover vertical space (e.g. on an empty board) and pushes the meta row
  // and list down the screen.
  scroll: {
    flexGrow: 0,
    flexShrink: 0,
  },
  chip: {
    width: DATE_CHIP_WIDTH,
    marginRight: DATE_CHIP_GAP,
    height: 66,
    borderRadius: radius.lg,
    alignItems: 'center',
    justifyContent: 'center',
    paddingTop: 6,
    paddingBottom: 6,
  },
  pressed: {
    opacity: 0.65,
  },
  weekday: {
    fontSize: 10,
    fontWeight: '700',
    letterSpacing: 0.5,
    textTransform: 'uppercase',
    lineHeight: 14,
  },
  todayLabel: {
    letterSpacing: 0.2,
  },
  dayNumber: {
    fontSize: 19,
    fontWeight: '700',
    lineHeight: 24,
    fontVariant: ['tabular-nums'],
  },
  dot: {
    width: 4,
    height: 4,
    borderRadius: 2,
    marginTop: 3,
  },
});
