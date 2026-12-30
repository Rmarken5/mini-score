import { SCOREBOARD_TIME_ZONE } from '../config';

/**
 * Pure date helpers. Calendar dates are passed around as `YYYY-MM-DD` strings
 * ("date keys") and all arithmetic is done in UTC on an explicit civil date, so
 * a device time zone can never shift a date by a day.
 */

export const DATE_KEY_PATTERN = /^\d{4}-\d{2}-\d{2}$/;

export interface CivilDate {
  year: number;
  /** 1-12 */
  month: number;
  /** 1-31 */
  day: number;
}

const WEEKDAYS_SHORT = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'] as const;
const WEEKDAYS_LONG = [
  'Sunday',
  'Monday',
  'Tuesday',
  'Wednesday',
  'Thursday',
  'Friday',
  'Saturday',
] as const;
const MONTHS_SHORT = [
  'Jan',
  'Feb',
  'Mar',
  'Apr',
  'May',
  'Jun',
  'Jul',
  'Aug',
  'Sep',
  'Oct',
  'Nov',
  'Dec',
] as const;
const MONTHS_LONG = [
  'January',
  'February',
  'March',
  'April',
  'May',
  'June',
  'July',
  'August',
  'September',
  'October',
  'November',
  'December',
] as const;

export function pad2(value: number): string {
  return value < 10 ? `0${value}` : String(value);
}

/** Formats a civil date (month 1-12) as `YYYY-MM-DD`. No time zone involved. */
export function formatDateKey(year: number, month: number, day: number): string {
  return `${String(year).padStart(4, '0')}-${pad2(month)}-${pad2(day)}`;
}

/** Strictly parses `YYYY-MM-DD` into a real calendar date, or returns null. */
export function parseDateKey(key: string): CivilDate | null {
  if (!DATE_KEY_PATTERN.test(key)) {
    return null;
  }
  const year = Number(key.slice(0, 4));
  const month = Number(key.slice(5, 7));
  const day = Number(key.slice(8, 10));
  if (month < 1 || month > 12 || day < 1 || day > 31) {
    return null;
  }
  const probe = new Date(0);
  probe.setUTCFullYear(year, month - 1, day);
  probe.setUTCHours(12, 0, 0, 0);
  if (
    probe.getUTCFullYear() !== year ||
    probe.getUTCMonth() !== month - 1 ||
    probe.getUTCDate() !== day
  ) {
    return null;
  }
  return { year, month, day };
}

function requireCivil(dateKey: string): CivilDate {
  const civil = parseDateKey(dateKey);
  if (!civil) {
    throw new RangeError(`Invalid date key: "${dateKey}"`);
  }
  return civil;
}

/** UTC noon for a civil date; used only for calendar math and weekday lookup. */
function civilToUtcNoon(civil: CivilDate): Date {
  const date = new Date(0);
  date.setUTCFullYear(civil.year, civil.month - 1, civil.day);
  date.setUTCHours(12, 0, 0, 0);
  return date;
}

/** The device-local calendar date as a `YYYY-MM-DD` key. */
export function toLocalDateKey(date: Date): string {
  return formatDateKey(date.getFullYear(), date.getMonth() + 1, date.getDate());
}

/**
 * Today's date key in the given time zone (America/New_York by default).
 * Falls back to the device-local date if Intl time zone data is unavailable.
 */
export function todayInTimeZone(now: Date = new Date(), timeZone: string = SCOREBOARD_TIME_ZONE): string {
  try {
    const formatter = new Intl.DateTimeFormat('en-US', {
      timeZone,
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
    });
    let year: number | undefined;
    let month: number | undefined;
    let day: number | undefined;
    for (const part of formatter.formatToParts(now)) {
      if (part.type === 'year') year = Number(part.value);
      if (part.type === 'month') month = Number(part.value);
      if (part.type === 'day') day = Number(part.value);
    }
    if (
      year !== undefined &&
      month !== undefined &&
      day !== undefined &&
      Number.isInteger(year) &&
      Number.isInteger(month) &&
      Number.isInteger(day)
    ) {
      const key = formatDateKey(year, month, day);
      if (parseDateKey(key)) {
        return key;
      }
    }
  } catch {
    // Intl or the time zone is unavailable in this runtime; fall through.
  }
  return toLocalDateKey(now);
}

/** Adds (or subtracts) whole calendar days to a date key. */
export function addDays(dateKey: string, delta: number): string {
  const civil = requireCivil(dateKey);
  if (!Number.isInteger(delta)) {
    throw new RangeError(`Invalid day delta: ${delta}`);
  }
  const date = civilToUtcNoon(civil);
  date.setUTCDate(date.getUTCDate() + delta);
  return formatDateKey(date.getUTCFullYear(), date.getUTCMonth() + 1, date.getUTCDate());
}

export interface DateStripDay {
  key: string;
  year: number;
  month: number;
  dayOfMonth: number;
  /** e.g. "Wed" */
  weekdayShort: string;
  /** e.g. "Wednesday" */
  weekdayLong: string;
  /** e.g. "Dec" */
  monthShort: string;
  /** e.g. "December" */
  monthLong: string;
  isToday: boolean;
  /** Full, screen-reader friendly label, e.g. "Today, Wednesday, December 30, 2026". */
  accessibilityLabel: string;
}

/**
 * Builds the horizontal date strip: `today - daysBefore` .. `today + daysAfter`.
 * Works across month, year, leap-day and DST boundaries.
 */
export function buildDateStrip(
  todayKey: string,
  daysBefore: number = 7,
  daysAfter: number = 7,
): DateStripDay[] {
  requireCivil(todayKey);
  if (!Number.isInteger(daysBefore) || !Number.isInteger(daysAfter) || daysBefore < 0 || daysAfter < 0) {
    throw new RangeError('Date strip bounds must be non-negative integers.');
  }
  const days: DateStripDay[] = [];
  for (let offset = -daysBefore; offset <= daysAfter; offset += 1) {
    const key = addDays(todayKey, offset);
    const utc = civilToUtcNoon(requireCivil(key));
    const weekdayIndex = utc.getUTCDay();
    const year = utc.getUTCFullYear();
    const month = utc.getUTCMonth() + 1;
    const dayOfMonth = utc.getUTCDate();
    const weekdayLong = WEEKDAYS_LONG[weekdayIndex];
    const monthLong = MONTHS_LONG[month - 1];
    const isToday = offset === 0;
    days.push({
      key,
      year,
      month,
      dayOfMonth,
      weekdayShort: WEEKDAYS_SHORT[weekdayIndex],
      weekdayLong,
      monthShort: MONTHS_SHORT[month - 1],
      monthLong,
      isToday,
      accessibilityLabel: `${isToday ? 'Today, ' : ''}${weekdayLong}, ${monthLong} ${dayOfMonth}, ${year}`,
    });
  }
  return days;
}

/** Compact human date for the list meta row, e.g. "Wed, Dec 30". */
export function formatMediumDate(dateKey: string): string {
  const civil = parseDateKey(dateKey);
  if (!civil) {
    return dateKey;
  }
  const weekdayIndex = civilToUtcNoon(civil).getUTCDay();
  return `${WEEKDAYS_SHORT[weekdayIndex]}, ${MONTHS_SHORT[civil.month - 1]} ${civil.day}`;
}

/** "Updated 15s ago" / "Updated 2m ago" / "Updated 1h ago" / "Updated 3d ago". */
export function formatUpdatedAgo(savedAt: number | null | undefined, now: number): string | null {
  if (savedAt === null || savedAt === undefined || !Number.isFinite(savedAt) || !Number.isFinite(now)) {
    return null;
  }
  const totalSeconds = Math.max(0, Math.floor((now - savedAt) / 1000));
  if (totalSeconds < 60) {
    return `Updated ${totalSeconds}s ago`;
  }
  const minutes = Math.floor(totalSeconds / 60);
  if (minutes < 60) {
    return `Updated ${minutes}m ago`;
  }
  const hours = Math.floor(minutes / 60);
  if (hours < 24) {
    return `Updated ${hours}h ago`;
  }
  const days = Math.floor(hours / 24);
  return `Updated ${days}d ago`;
}
