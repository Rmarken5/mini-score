import {
  addDays,
  addMonths,
  buildDateStrip,
  buildMonthGrid,
  daysInMonth,
  formatDateKey,
  formatLongDate,
  formatMediumDate,
  formatMonthYear,
  formatUpdatedAgo,
  MONTH_GRID_CELLS,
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

  describe('with an explicit today key', () => {
    it('does not mark the centre chip as Today when the window is anchored elsewhere', () => {
      const days = buildDateStrip('2027-02-10', 7, 7, '2026-12-30');

      expect(days).toHaveLength(15);
      expect(days[0]?.key).toBe('2027-02-03');
      expect(days[7]?.key).toBe('2027-02-10');
      expect(days[14]?.key).toBe('2027-02-17');
      expect(days[7]).toMatchObject({
        weekdayShort: 'Wed',
        weekdayLong: 'Wednesday',
        monthLong: 'February',
        year: 2027,
        isToday: false,
        accessibilityLabel: 'Wednesday, February 10, 2027',
      });
      expect(days.filter((day) => day.isToday)).toHaveLength(0);
      expect(days.every((day) => !day.accessibilityLabel.startsWith('Today, '))).toBe(true);
    });

    it('marks today only when today actually falls inside the window', () => {
      const days = buildDateStrip('2027-01-02', 7, 7, '2026-12-30');
      const todayDays = days.filter((day) => day.isToday);

      expect(days[0]?.key).toBe('2026-12-26');
      expect(days[14]?.key).toBe('2027-01-09');
      expect(todayDays).toHaveLength(1);
      expect(todayDays[0]).toMatchObject({
        key: '2026-12-30',
        isToday: true,
        accessibilityLabel: 'Today, Wednesday, December 30, 2026',
      });
      expect(days[4]?.key).toBe('2026-12-30');
      expect(days[7]).toMatchObject({
        key: '2027-01-02',
        isToday: false,
        accessibilityLabel: 'Saturday, January 2, 2027',
      });
      // The Today prefix is applied to today's chip only.
      expect(days.filter((day) => day.accessibilityLabel.startsWith('Today, '))).toHaveLength(1);
    });

    it('rejects an invalid today key', () => {
      expect(() => buildDateStrip('2026-12-30', 7, 7, 'not-a-date')).toThrow(RangeError);
      expect(() => buildDateStrip('2026-12-30', 7, 7, '2026-02-30')).toThrow(RangeError);
    });
  });
});

describe('addMonths', () => {
  it('moves within a year', () => {
    expect(addMonths(2026, 12, 0)).toEqual({ year: 2026, month: 12 });
    expect(addMonths(2026, 1, 1)).toEqual({ year: 2026, month: 2 });
    expect(addMonths(2026, 12, -1)).toEqual({ year: 2026, month: 11 });
    expect(addMonths(2026, 6, 5)).toEqual({ year: 2026, month: 11 });
  });

  it('rolls over years forward and backward', () => {
    expect(addMonths(2026, 12, 1)).toEqual({ year: 2027, month: 1 });
    expect(addMonths(2026, 1, -1)).toEqual({ year: 2025, month: 12 });
    expect(addMonths(2026, 11, 3)).toEqual({ year: 2027, month: 2 });
    expect(addMonths(2026, 2, -3)).toEqual({ year: 2025, month: 11 });
  });

  it('handles large positive and negative deltas', () => {
    expect(addMonths(2026, 12, 13)).toEqual({ year: 2028, month: 1 });
    expect(addMonths(2026, 1, -13)).toEqual({ year: 2024, month: 12 });
    expect(addMonths(2026, 12, 0)).toEqual({ year: 2026, month: 12 });
    expect(addMonths(2026, 12, -12)).toEqual({ year: 2025, month: 12 });
    expect(addMonths(2026, 1, -12)).toEqual({ year: 2025, month: 1 });
  });

  it('always returns a month between 1 and 12', () => {
    for (let year = 2024; year <= 2028; year += 1) {
      for (let month = 1; month <= 12; month += 1) {
        for (let delta = -30; delta <= 30; delta += 1) {
          const next = addMonths(year, month, delta);
          expect(next.month).toBeGreaterThanOrEqual(1);
          expect(next.month).toBeLessThanOrEqual(12);
          const total = next.year * 12 + (next.month - 1);
          expect(total).toBe(year * 12 + (month - 1) + delta);
        }
      }
    }
  });

  it('rejects invalid input', () => {
    expect(() => addMonths(2026, 0, 1)).toThrow(RangeError);
    expect(() => addMonths(2026, 13, 1)).toThrow(RangeError);
    expect(() => addMonths(2026, 1, 1.5)).toThrow(RangeError);
    expect(() => addMonths(2026.5, 1, 1)).toThrow(RangeError);
  });
});

describe('daysInMonth', () => {
  it('returns the usual month lengths', () => {
    expect([1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12].map((month) => daysInMonth(2026, month))).toEqual([
      31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31,
    ]);
    expect(daysInMonth(2026, 4)).toBe(30);
    expect(daysInMonth(2026, 12)).toBe(31);
  });

  it('handles Gregorian leap years', () => {
    expect(daysInMonth(2028, 2)).toBe(29);
    expect(daysInMonth(2024, 2)).toBe(29);
    expect(daysInMonth(2000, 2)).toBe(29);
    expect(daysInMonth(2027, 2)).toBe(28);
    expect(daysInMonth(2026, 2)).toBe(28);
    expect(daysInMonth(1900, 2)).toBe(28);
    expect(daysInMonth(2100, 2)).toBe(28);
  });

  it('rejects invalid months', () => {
    expect(() => daysInMonth(2026, 0)).toThrow(RangeError);
    expect(() => daysInMonth(2026, 13)).toThrow(RangeError);
    expect(() => daysInMonth(2026, 2.5)).toThrow(RangeError);
  });
});

describe('buildMonthGrid', () => {
  it('always returns a fixed grid of 42 cells', () => {
    expect(MONTH_GRID_CELLS).toBe(42);
    for (let year = 2024; year <= 2028; year += 1) {
      for (let month = 1; month <= 12; month += 1) {
        expect(buildMonthGrid(year, month)).toHaveLength(42);
      }
    }
  });

  it('pads a month that starts mid-week (December 2026 starts on Tuesday)', () => {
    const cells = buildMonthGrid(2026, 12);

    expect(cells).toHaveLength(42);
    expect(cells[0]).toBeNull();
    expect(cells[1]).toBeNull();
    expect(cells[2]).toMatchObject({
      key: '2026-12-01',
      year: 2026,
      month: 12,
      dayOfMonth: 1,
      weekdayShort: 'Tue',
      weekdayLong: 'Tuesday',
      monthShort: 'Dec',
      monthLong: 'December',
      isToday: false,
      accessibilityLabel: 'Tuesday, December 1, 2026',
    });
    expect(cells[32]?.key).toBe('2026-12-31');
    expect(cells[32]).toMatchObject({
      weekdayShort: 'Thu',
      weekdayLong: 'Thursday',
      accessibilityLabel: 'Thursday, December 31, 2026',
    });
    expect(cells[33]).toBeNull();
    expect(cells[41]).toBeNull();
    expect(cells.slice(33).every((cell) => cell === null)).toBe(true);
    expect(cells.filter((cell) => cell !== null)).toHaveLength(31);
  });

  it('has no leading padding when a month starts on Sunday (June 2025)', () => {
    const cells = buildMonthGrid(2025, 6);

    expect(cells[0]).toMatchObject({
      key: '2025-06-01',
      weekdayShort: 'Sun',
      weekdayLong: 'Sunday',
      isToday: false,
      accessibilityLabel: 'Sunday, June 1, 2025',
    });
    expect(cells[29]?.key).toBe('2025-06-30');
    expect(cells[29]).toMatchObject({ weekdayShort: 'Mon', weekdayLong: 'Monday' });
    expect(cells.slice(30).every((cell) => cell === null)).toBe(true);
    expect(cells.filter((cell) => cell !== null)).toHaveLength(30);
  });

  it('pads a month that starts on Monday (February 2027) with exactly one leading blank', () => {
    const cells = buildMonthGrid(2027, 2);

    expect(cells[0]).toBeNull();
    expect(cells[1]).toMatchObject({
      key: '2027-02-01',
      weekdayShort: 'Mon',
      weekdayLong: 'Monday',
      accessibilityLabel: 'Monday, February 1, 2027',
    });
    expect(cells[28]).toMatchObject({
      key: '2027-02-28',
      weekdayShort: 'Sun',
      weekdayLong: 'Sunday',
      accessibilityLabel: 'Sunday, February 28, 2027',
    });
    expect(cells.slice(29).every((cell) => cell === null)).toBe(true);
    expect(cells.filter((cell) => cell !== null)).toHaveLength(28);
  });

  it('includes the leap day in February 2028', () => {
    const cells = buildMonthGrid(2028, 2);
    const days = cells.filter((cell): cell is NonNullable<typeof cell> => cell !== null);

    expect(days).toHaveLength(29);
    expect(days[0]).toMatchObject({ key: '2028-02-01', weekdayShort: 'Tue' });
    expect(days[28]).toMatchObject({
      key: '2028-02-29',
      dayOfMonth: 29,
      weekdayShort: 'Tue',
      weekdayLong: 'Tuesday',
      isToday: false,
      accessibilityLabel: 'Tuesday, February 29, 2028',
    });
    // 2027 is not a leap year, so its grid has 28 days and no Feb 29.
    const nonLeap = buildMonthGrid(2027, 2).filter((cell) => cell !== null);
    expect(nonLeap).toHaveLength(28);
    expect(nonLeap.some((day) => day.key === '2027-02-29')).toBe(false);
  });

  it('places every day on its real weekday and keeps cells contiguous', () => {
    const cells = buildMonthGrid(2026, 12);
    const days = cells.filter((cell): cell is NonNullable<typeof cell> => cell !== null);
    const weekdays = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];

    days.forEach((day, index) => {
      expect(day.key).toBe(formatDateKey(2026, 12, index + 1));
      expect(day.dayOfMonth).toBe(index + 1);
      expect(day.weekdayShort).toBe(weekdays[(2 + index) % 7]);
      expect(day.isToday).toBe(false);
      expect(day.accessibilityLabel.startsWith('Today, ')).toBe(false);
    });
  });

  it('rejects invalid months', () => {
    expect(() => buildMonthGrid(2026, 0)).toThrow(RangeError);
    expect(() => buildMonthGrid(2026, 13)).toThrow(RangeError);
  });
});

describe('formatMonthYear', () => {
  it('formats month and year in long form', () => {
    expect(formatMonthYear(2026, 12)).toBe('December 2026');
    expect(formatMonthYear(2027, 1)).toBe('January 2027');
    expect(formatMonthYear(2025, 6)).toBe('June 2025');
    expect(formatMonthYear(2028, 2)).toBe('February 2028');
  });

  it('rejects invalid months', () => {
    expect(() => formatMonthYear(2026, 0)).toThrow(RangeError);
    expect(() => formatMonthYear(2026, 13)).toThrow(RangeError);
  });
});

describe('formatLongDate', () => {
  it('formats a full weekday, month, day and year', () => {
    expect(formatLongDate('2026-12-30')).toBe('Wednesday, December 30, 2026');
    expect(formatLongDate('2027-01-01')).toBe('Friday, January 1, 2027');
    expect(formatLongDate('2028-02-29')).toBe('Tuesday, February 29, 2028');
  });

  it('returns the input unchanged when it is not a valid date key', () => {
    expect(formatLongDate('not-a-date')).toBe('not-a-date');
    expect(formatLongDate('2026-02-30')).toBe('2026-02-30');
  });
});

describe('formatMediumDate', () => {
  it('formats a compact human date', () => {
    expect(formatMediumDate('2026-12-30')).toBe('Wed, Dec 30');
    expect(formatMediumDate('2027-01-01')).toBe('Fri, Jan 1');
    expect(formatMediumDate('2025-06-15')).toBe('Sun, Jun 15');
  });

  it('appends the year only when a reference date falls in another year', () => {
    expect(formatMediumDate('2025-06-15', '2026-12-30')).toBe('Sun, Jun 15, 2025');
    expect(formatMediumDate('2027-02-08', '2026-12-30')).toBe('Mon, Feb 8, 2027');
    expect(formatMediumDate('2026-12-23', '2026-12-30')).toBe('Wed, Dec 23');
    expect(formatMediumDate('2027-01-01', '2027-06-15')).toBe('Fri, Jan 1');
  });

  it('ignores an invalid reference date', () => {
    expect(formatMediumDate('2025-06-15', 'bad-reference')).toBe('Sun, Jun 15');
    expect(formatMediumDate('2025-06-15', '')).toBe('Sun, Jun 15');
  });

  it('returns the input unchanged when it is not a valid date key', () => {
    expect(formatMediumDate('not-a-date')).toBe('not-a-date');
    expect(formatMediumDate('2026-02-30', '2026-12-30')).toBe('2026-02-30');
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
