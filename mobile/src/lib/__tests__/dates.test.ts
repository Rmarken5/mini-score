import {
  addDays,
  buildDateStrip,
  formatDateKey,
  formatMediumDate,
  formatUpdatedAgo,
  parseDateKey,
  toLocalDateKey,
  todayInTimeZone,
} from '../dates';

describe('date key helpers', () => {
  it('formats and parses civil dates without involving a time zone', () => {
    expect(formatDateKey(2026, 12, 30)).toBe('2026-12-30');
    expect(formatDateKey(2027, 1, 5)).toBe('2027-01-05');
    expect(parseDateKey('2026-12-30')).toEqual({ year: 2026, month: 12, day: 30 });
    expect(parseDateKey('2028-02-29')).toEqual({ year: 2028, month: 2, day: 29 });
  });

  it.each(['2026-2-3', '2026-02-30', '2026-13-01', '2026-00-10', '2026-04-31', '2027-02-29', '', 'today', '2026-12-30T00:00:00Z'])(
    'rejects invalid date key %p',
    (value) => {
      expect(parseDateKey(value)).toBeNull();
    },
  );
});

describe('todayInTimeZone', () => {
  it('uses America/New_York by default (EST, UTC-5) late in the UTC day', () => {
    // 2026-12-31 04:30 UTC is still 2026-12-30 23:30 in New York.
    expect(todayInTimeZone(new Date('2026-12-31T04:30:00Z'))).toBe('2026-12-30');
  });

  it('rolls over to the new year at Eastern midnight, not UTC midnight', () => {
    // 05:00 UTC on Jan 1 is midnight EST in New York.
    expect(todayInTimeZone(new Date('2027-01-01T05:00:00Z'))).toBe('2027-01-01');
    expect(todayInTimeZone(new Date('2027-01-01T04:59:59Z'))).toBe('2026-12-31');
    expect(todayInTimeZone(new Date('2026-12-31T05:00:00Z'))).toBe('2026-12-31');
    expect(todayInTimeZone(new Date('2026-12-31T04:59:59Z'))).toBe('2026-12-30');
  });

  it('handles daylight saving time (EDT, UTC-4)', () => {
    // 2026-07-01 03:30 UTC is 2026-06-30 23:30 in New York.
    expect(todayInTimeZone(new Date('2026-07-01T03:30:00Z'))).toBe('2026-06-30');
    // 2026-07-01 04:00 UTC is 2026-07-01 00:00 in New York.
    expect(todayInTimeZone(new Date('2026-07-01T04:00:00Z'))).toBe('2026-07-01');
  });

  it('supports an injected time zone', () => {
    expect(todayInTimeZone(new Date('2026-12-31T04:30:00Z'), 'UTC')).toBe('2026-12-31');
  });

  it('falls back to the device-local date when the time zone is invalid', () => {
    const localNoon = new Date(2026, 11, 30, 12, 0, 0);
    expect(todayInTimeZone(localNoon, 'Not/A_Real_Zone')).toBe(toLocalDateKey(localNoon));
    expect(toLocalDateKey(localNoon)).toBe('2026-12-30');
  });
});

describe('addDays', () => {
  it('crosses month and year boundaries in both directions', () => {
    expect(addDays('2026-12-30', 2)).toBe('2027-01-01');
    expect(addDays('2026-12-30', -30)).toBe('2026-11-30');
    expect(addDays('2026-01-01', -1)).toBe('2025-12-31');
    expect(addDays('2026-03-01', -1)).toBe('2026-02-28');
  });

  it('handles leap years', () => {
    expect(addDays('2028-02-28', 1)).toBe('2028-02-29');
    expect(addDays('2028-02-28', 2)).toBe('2028-03-01');
    expect(addDays('2028-03-01', -1)).toBe('2028-02-29');
    expect(addDays('2027-02-28', 1)).toBe('2027-03-01');
  });

  it('is a no-op for zero and supports larger jumps', () => {
    expect(addDays('2026-12-30', 0)).toBe('2026-12-30');
    expect(addDays('2026-12-30', 365)).toBe('2027-12-30');
    expect(addDays('2027-12-30', 366)).toBe('2028-12-30');
    expect(addDays('2028-12-30', 366)).toBe('2029-12-31');
  });

  it('throws for invalid date keys', () => {
    expect(() => addDays('2026-02-30', 1)).toThrow(RangeError);
    expect(() => addDays('nope', 1)).toThrow(RangeError);
    expect(() => addDays('2026-12-30', 1.5)).toThrow(RangeError);
  });
});

describe('buildDateStrip', () => {
  it('builds 15 days from today-7 to today+7 with exactly one Today marker', () => {
    const days = buildDateStrip('2026-12-30');

    expect(days).toHaveLength(15);
    expect(days[0]?.key).toBe('2026-12-23');
    expect(days[7]?.key).toBe('2026-12-30');
    expect(days[14]?.key).toBe('2027-01-06');
    expect(days.filter((day) => day.isToday)).toHaveLength(1);
    expect(days[7]).toMatchObject({
      key: '2026-12-30',
      year: 2026,
      month: 12,
      dayOfMonth: 30,
      weekdayShort: 'Wed',
      weekdayLong: 'Wednesday',
      monthShort: 'Dec',
      monthLong: 'December',
      isToday: true,
      accessibilityLabel: 'Today, Wednesday, December 30, 2026',
    });
    expect(days[8]).toMatchObject({
      key: '2026-12-31',
      weekdayShort: 'Thu',
      isToday: false,
      accessibilityLabel: 'Thursday, December 31, 2026',
    });
    expect(days[6]).toMatchObject({ key: '2026-12-29', weekdayShort: 'Tue', isToday: false });
  });

  it('labels month and year boundaries correctly', () => {
    const days = buildDateStrip('2026-12-31');
    const byKey = new Map(days.map((day) => [day.key, day]));

    expect(days[0]?.key).toBe('2026-12-24');
    expect(days[14]?.key).toBe('2027-01-07');
    expect(byKey.get('2027-01-01')).toMatchObject({
      weekdayShort: 'Fri',
      monthShort: 'Jan',
      monthLong: 'January',
      dayOfMonth: 1,
      year: 2027,
      accessibilityLabel: 'Friday, January 1, 2027',
    });
  });

  it('crosses a leap day and a month boundary', () => {
    const days = buildDateStrip('2028-03-01', 2, 2);
    expect(days.map((day) => day.key)).toEqual([
      '2028-02-28',
      '2028-02-29',
      '2028-03-01',
      '2028-03-02',
      '2028-03-03',
    ]);
    expect(days[1]).toMatchObject({ weekdayShort: 'Tue', monthShort: 'Feb', dayOfMonth: 29 });
  });

  it('supports custom radii and rejects bad input', () => {
    expect(buildDateStrip('2026-12-30', 0, 1).map((day) => day.key)).toEqual([
      '2026-12-30',
      '2026-12-31',
    ]);
    expect(() => buildDateStrip('2026-12-30', -1, 1)).toThrow(RangeError);
    expect(() => buildDateStrip('bad')).toThrow(RangeError);
  });
});

describe('formatMediumDate', () => {
  it('formats a compact human date', () => {
    expect(formatMediumDate('2026-12-30')).toBe('Wed, Dec 30');
    expect(formatMediumDate('2027-01-01')).toBe('Fri, Jan 1');
  });

  it('returns the input unchanged when it is not a valid date key', () => {
    expect(formatMediumDate('not-a-date')).toBe('not-a-date');
  });
});

describe('formatUpdatedAgo', () => {
  const savedAt = 1_800_000_000_000;

  it('returns null without a timestamp', () => {
    expect(formatUpdatedAgo(null, savedAt)).toBeNull();
    expect(formatUpdatedAgo(undefined, savedAt)).toBeNull();
    expect(formatUpdatedAgo(Number.NaN, savedAt)).toBeNull();
  });

  it('formats seconds, minutes, hours and days', () => {
    expect(formatUpdatedAgo(savedAt, savedAt)).toBe('Updated 0s ago');
    expect(formatUpdatedAgo(savedAt, savedAt + 15_000)).toBe('Updated 15s ago');
    expect(formatUpdatedAgo(savedAt, savedAt + 59_999)).toBe('Updated 59s ago');
    expect(formatUpdatedAgo(savedAt, savedAt + 60_000)).toBe('Updated 1m ago');
    expect(formatUpdatedAgo(savedAt, savedAt + 59 * 60_000)).toBe('Updated 59m ago');
    expect(formatUpdatedAgo(savedAt, savedAt + 60 * 60_000)).toBe('Updated 1h ago');
    expect(formatUpdatedAgo(savedAt, savedAt + 23 * 3_600_000)).toBe('Updated 23h ago');
    expect(formatUpdatedAgo(savedAt, savedAt + 24 * 3_600_000)).toBe('Updated 1d ago');
  });

  it('never reports a negative age if the device clock moved backwards', () => {
    expect(formatUpdatedAgo(savedAt, savedAt - 30_000)).toBe('Updated 0s ago');
  });
});
