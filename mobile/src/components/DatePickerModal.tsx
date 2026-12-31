import { useCallback, useEffect, useState } from 'react';
import { Modal, Pressable, StyleSheet, Text, View } from 'react-native';

import {
  addMonths,
  buildMonthGrid,
  formatMonthYear,
  parseDateKey,
  todayInTimeZone,
  type DateStripDay,
  type MonthCursor,
} from '../lib/dates';
import { radius, spacing, usePalette } from '../theme';

const WEEKDAY_HEADERS = ['Su', 'Mo', 'Tu', 'We', 'Th', 'Fr', 'Sa'] as const;
const GRID_ROWS = 6;
const GRID_COLUMNS = 7;

interface DatePickerModalProps {
  visible: boolean;
  selectedDate: string;
  today: string;
  onSelect: (dateKey: string) => void;
  onClose: () => void;
}

/** Month to show when the picker opens, falling back to today for bad input. */
function monthForDate(dateKey: string, fallbackKey: string): MonthCursor {
  const civil = parseDateKey(dateKey) ?? parseDateKey(fallbackKey) ?? parseDateKey(todayInTimeZone());
  if (civil) {
    return { year: civil.year, month: civil.month };
  }
  return { year: 1970, month: 1 };
}

/** Splits the flat 42-cell month grid into six rows of seven. */
function toWeeks(cells: (DateStripDay | null)[]): (DateStripDay | null)[][] {
  const weeks: (DateStripDay | null)[][] = [];
  for (let row = 0; row < GRID_ROWS; row += 1) {
    weeks.push(cells.slice(row * GRID_COLUMNS, (row + 1) * GRID_COLUMNS));
  }
  return weeks;
}

/**
 * Month calendar shown in a centred modal card. Plain views + Pressables only,
 * so it behaves the same on iOS, Android and web. Selecting a day (or Today)
 * reports the date key through `onSelect`; the parent closes the modal.
 */
export function DatePickerModal({
  visible,
  selectedDate,
  today,
  onSelect,
  onClose,
}: DatePickerModalProps) {
  const palette = usePalette();
  const [month, setMonth] = useState<MonthCursor>(() => monthForDate(selectedDate, today));

  // Keep the shown month in sync while the modal is closed (after picking a
  // date, jumping to today, or closing mid-browse) so reopening shows the
  // selected date's month on its very first frame, with no stale-month flash.
  useEffect(() => {
    if (!visible) {
      setMonth(monthForDate(selectedDate, today));
    }
  }, [visible, selectedDate, today]);

  const handlePreviousMonth = useCallback(() => {
    setMonth((current) => addMonths(current.year, current.month, -1));
  }, []);

  const handleNextMonth = useCallback(() => {
    setMonth((current) => addMonths(current.year, current.month, 1));
  }, []);

  const weeks = toWeeks(buildMonthGrid(month.year, month.month));

  return (
    <Modal
      visible={visible}
      transparent
      animationType="fade"
      onRequestClose={onClose}
      testID="date-picker-modal"
    >
      <View style={styles.backdrop}>
        <Pressable
          testID="calendar-backdrop"
          accessibilityRole="button"
          accessibilityLabel="Close date picker"
          onPress={onClose}
          style={StyleSheet.absoluteFill}
        />
        <View
          style={[styles.card, { backgroundColor: palette.surface, borderColor: palette.border }]}
        >
          <View style={styles.header}>
            <Pressable
              testID="calendar-prev-month"
              accessibilityRole="button"
              accessibilityLabel="Previous month"
              onPress={handlePreviousMonth}
              hitSlop={4}
              style={({ pressed }) => [styles.navButton, pressed && styles.pressed]}
            >
              <Text style={[styles.navGlyph, { color: palette.text }]}>‹</Text>
            </Pressable>
            <Text
              testID="calendar-month-label"
              accessibilityRole="header"
              style={[styles.monthLabel, { color: palette.text }]}
            >
              {formatMonthYear(month.year, month.month)}
            </Text>
            <Pressable
              testID="calendar-next-month"
              accessibilityRole="button"
              accessibilityLabel="Next month"
              onPress={handleNextMonth}
              hitSlop={4}
              style={({ pressed }) => [styles.navButton, pressed && styles.pressed]}
            >
              <Text style={[styles.navGlyph, { color: palette.text }]}>›</Text>
            </Pressable>
          </View>

          <View
            style={styles.weekRow}
            accessibilityElementsHidden
            importantForAccessibility="no-hide-descendants"
          >
            {WEEKDAY_HEADERS.map((label) => (
              <Text key={label} style={[styles.weekdayLabel, { color: palette.textTertiary }]}>
                {label}
              </Text>
            ))}
          </View>

          <View testID="calendar-grid">
            {weeks.map((week, weekIndex) => (
              <View key={weekIndex} style={styles.weekRow}>
                {week.map((day, dayIndex) => {
                  if (!day) {
                    return (
                      <View
                        key={`empty-${weekIndex}-${dayIndex}`}
                        testID="calendar-empty-cell"
                        style={styles.cell}
                      />
                    );
                  }
                  const selected = day.key === selectedDate;
                  const isToday = day.key === today;
                  const accessibilityLabel = isToday
                    ? `Today, ${day.accessibilityLabel}`
                    : day.accessibilityLabel;

                  return (
                    <View key={day.key} style={styles.cell}>
                      <Pressable
                        testID={`calendar-day-${day.key}`}
                        accessibilityRole="button"
                        accessibilityLabel={accessibilityLabel}
                        accessibilityState={{ selected }}
                        onPress={() => onSelect(day.key)}
                        style={({ pressed }) => [styles.dayButton, pressed && styles.pressed]}
                      >
                        <View
                          style={[
                            styles.dayBadge,
                            selected && { backgroundColor: palette.accent },
                            !selected && isToday && { backgroundColor: palette.accentSoft },
                          ]}
                        >
                          <Text
                            maxFontSizeMultiplier={1.2}
                            style={[
                              styles.dayNumber,
                              {
                                color: selected
                                  ? palette.onAccent
                                  : isToday
                                    ? palette.accentText
                                    : palette.text,
                              },
                              (selected || isToday) && styles.dayNumberEmphasis,
                            ]}
                          >
                            {day.dayOfMonth}
                          </Text>
                        </View>
                        <View
                          style={[
                            styles.todayDot,
                            {
                              backgroundColor: isToday
                                ? selected
                                  ? palette.accent
                                  : palette.accentText
                                : 'transparent',
                            },
                          ]}
                        />
                      </Pressable>
                    </View>
                  );
                })}
              </View>
            ))}
          </View>

          <View style={[styles.footer, { borderTopColor: palette.divider }]}>
            <Pressable
              testID="calendar-today"
              accessibilityRole="button"
              onPress={() => onSelect(today)}
              hitSlop={4}
              style={({ pressed }) => [
                styles.todayButton,
                { backgroundColor: palette.accentSoft },
                pressed && styles.pressed,
              ]}
            >
              <Text style={[styles.todayButtonText, { color: palette.accentText }]}>Today</Text>
            </Pressable>
            <Pressable
              testID="calendar-close"
              accessibilityRole="button"
              onPress={onClose}
              hitSlop={4}
              style={({ pressed }) => [styles.closeButton, pressed && styles.pressed]}
            >
              <Text style={[styles.closeButtonText, { color: palette.textSecondary }]}>Close</Text>
            </Pressable>
          </View>
        </View>
      </View>
    </Modal>
  );
}

const styles = StyleSheet.create({
  backdrop: {
    flex: 1,
    alignItems: 'center',
    justifyContent: 'center',
    padding: spacing.lg,
    backgroundColor: 'rgba(8, 12, 16, 0.55)',
  },
  card: {
    width: '100%',
    maxWidth: 360,
    borderRadius: radius.lg,
    borderWidth: StyleSheet.hairlineWidth,
    paddingTop: spacing.md,
    paddingBottom: spacing.md,
    paddingHorizontal: spacing.md,
    shadowColor: '#000000',
    shadowOpacity: 0.18,
    shadowRadius: 24,
    shadowOffset: { width: 0, height: 10 },
    elevation: 8,
  },
  header: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingHorizontal: spacing.xs,
  },
  navButton: {
    width: 44,
    height: 44,
    borderRadius: radius.pill,
    alignItems: 'center',
    justifyContent: 'center',
  },
  navGlyph: {
    fontSize: 26,
    lineHeight: 28,
    fontWeight: '600',
    marginTop: -2,
  },
  monthLabel: {
    flex: 1,
    textAlign: 'center',
    fontSize: 16,
    fontWeight: '700',
    letterSpacing: -0.1,
  },
  pressed: {
    opacity: 0.6,
  },
  weekRow: {
    flexDirection: 'row',
    alignItems: 'center',
  },
  weekdayLabel: {
    flex: 1,
    textAlign: 'center',
    fontSize: 11,
    fontWeight: '700',
    letterSpacing: 0.4,
    textTransform: 'uppercase',
    paddingVertical: spacing.xs,
  },
  cell: {
    flex: 1,
    alignItems: 'center',
  },
  dayButton: {
    width: '100%',
    height: 44,
    alignItems: 'center',
    justifyContent: 'center',
  },
  dayBadge: {
    width: 34,
    height: 34,
    borderRadius: radius.pill,
    alignItems: 'center',
    justifyContent: 'center',
  },
  dayNumber: {
    fontSize: 14,
    fontWeight: '500',
    fontVariant: ['tabular-nums'],
  },
  dayNumberEmphasis: {
    fontWeight: '700',
  },
  todayDot: {
    width: 4,
    height: 4,
    borderRadius: 2,
    marginTop: 1,
  },
  footer: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    borderTopWidth: StyleSheet.hairlineWidth,
    marginTop: spacing.xs,
    paddingTop: spacing.md,
    paddingHorizontal: spacing.xs,
  },
  todayButton: {
    height: 36,
    paddingHorizontal: spacing.lg,
    borderRadius: radius.pill,
    alignItems: 'center',
    justifyContent: 'center',
  },
  todayButtonText: {
    fontSize: 13,
    fontWeight: '700',
    letterSpacing: 0.2,
  },
  closeButton: {
    height: 36,
    paddingHorizontal: spacing.md,
    borderRadius: radius.pill,
    alignItems: 'center',
    justifyContent: 'center',
  },
  closeButtonText: {
    fontSize: 13,
    fontWeight: '600',
    letterSpacing: 0.2,
  },
});
