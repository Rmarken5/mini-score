import { fireEvent, render, screen } from '@testing-library/react-native';
import { StyleSheet } from 'react-native';

import { DateStrip, stripCenterIndex } from '../DateStrip';
import { buildDateStrip } from '../../lib/dates';

const days = buildDateStrip('2026-12-30');

describe('DateStrip', () => {
  it('does not grow vertically to absorb leftover space on empty boards', async () => {
    await render(<DateStrip days={days} selectedDate="2026-12-30" onSelect={jest.fn()} />);

    const style = StyleSheet.flatten(screen.getByLabelText('Dates').props.style);
    expect(style.flexGrow).toBe(0);
    expect(style.flexShrink).toBe(0);
  });

  it('renders a chip for every day with weekday short, day number and a Today marker', async () => {
    await render(<DateStrip days={days} selectedDate="2026-12-30" onSelect={jest.fn()} />);

    expect(screen.getAllByTestId(/^date-chip-/)).toHaveLength(15);
    expect(screen.getByText('Today')).toBeOnTheScreen();
    expect(screen.getByText('23')).toBeOnTheScreen();
    expect(screen.getByText('6')).toBeOnTheScreen();
    // Weekdays are shown for non-today chips (each weekday appears at least
    // once in a 15-day window; today's chip shows "Today" instead).
    expect(screen.getAllByText('Thu').length).toBeGreaterThanOrEqual(1);
    expect(screen.getAllByText('Wed').length).toBeGreaterThanOrEqual(1);
    expect(screen.getAllByText('Today')).toHaveLength(1);
  });

  it('exposes accessible labels and marks the selected date', async () => {
    await render(<DateStrip days={days} selectedDate="2026-12-30" onSelect={jest.fn()} />);

    const todayChip = screen.getByLabelText('Today, Wednesday, December 30, 2026');
    expect(todayChip).toBeSelected();

    const tomorrowChip = screen.getByLabelText('Thursday, December 31, 2026');
    expect(tomorrowChip).not.toBeSelected();

    expect(screen.getByRole('button', { name: 'Today, Wednesday, December 30, 2026' })).toBe(todayChip);
  });

  it('highlights whichever date is selected, including non-today dates', async () => {
    await render(<DateStrip days={days} selectedDate="2027-01-02" onSelect={jest.fn()} />);

    expect(screen.getByLabelText('Saturday, January 2, 2027')).toBeSelected();
    expect(screen.getByLabelText('Today, Wednesday, December 30, 2026')).not.toBeSelected();
  });

  it('calls onSelect with the date key when a day is pressed', async () => {
    const onSelect = jest.fn();
    await render(<DateStrip days={days} selectedDate="2026-12-30" onSelect={onSelect} />);

    await fireEvent.press(screen.getByLabelText('Thursday, December 31, 2026'));
    expect(onSelect).toHaveBeenLastCalledWith('2026-12-31');

    await fireEvent.press(screen.getByLabelText('Wednesday, December 23, 2026'));
    expect(onSelect).toHaveBeenLastCalledWith('2026-12-23');

    expect(onSelect).toHaveBeenCalledTimes(2);
  });

  it('labels the chip for the first day after a year boundary', async () => {
    const newYearDays = buildDateStrip('2026-12-31');
    const onSelect = jest.fn();
    await render(<DateStrip days={newYearDays} selectedDate="2026-12-31" onSelect={onSelect} />);

    await fireEvent.press(screen.getByLabelText('Friday, January 1, 2027'));
    expect(onSelect).toHaveBeenCalledWith('2027-01-01');
  });

  it('renders a strip anchored away from today without any Today marker', async () => {
    const anchoredDays = buildDateStrip('2027-02-10', 7, 7, '2026-12-30');
    await render(<DateStrip days={anchoredDays} selectedDate="2027-02-10" onSelect={jest.fn()} />);

    expect(screen.getAllByTestId(/^date-chip-/)).toHaveLength(15);
    expect(screen.queryByText('Today')).toBeNull();
    const chips = screen.getAllByTestId(/^date-chip-/);
    expect(chips[7]).toHaveProp('testID', 'date-chip-2027-02-10');
    expect(chips[7]).toBeSelected();
    expect(chips[7]).toHaveAccessibleName('Wednesday, February 10, 2027');
    // Today's chip is outside the window.
    expect(screen.queryByTestId('date-chip-2026-12-30')).toBeNull();
  });

  it('marks today only when today is inside the anchored window', async () => {
    const anchoredDays = buildDateStrip('2027-01-02', 7, 7, '2026-12-30');
    await render(<DateStrip days={anchoredDays} selectedDate="2027-01-02" onSelect={jest.fn()} />);

    const chips = screen.getAllByTestId(/^date-chip-/);
    expect(chips[4]).toHaveProp('testID', 'date-chip-2026-12-30');
    expect(chips[4]).toHaveAccessibleName('Today, Wednesday, December 30, 2026');
    expect(chips[4]).not.toBeSelected();
    expect(screen.getByText('Today')).toBeOnTheScreen();
    expect(chips[7]).toHaveProp('testID', 'date-chip-2027-01-02');
    expect(chips[7]).toBeSelected();
    expect(screen.getAllByText('Today')).toHaveLength(1);
  });
});

describe('stripCenterIndex', () => {
  it('centres the selected chip on first mount, which is today by default', () => {
    expect(stripCenterIndex(days, '2026-12-30')).toBe(7);
    expect(stripCenterIndex(days, '2027-01-02')).toBe(10);
  });

  it('is 7 for a window rebuilt around the selected date', () => {
    const anchoredDays = buildDateStrip('2027-02-10', 7, 7, '2026-12-30');
    expect(stripCenterIndex(anchoredDays, '2027-02-10')).toBe(7);
  });

  it("falls back to today's chip when the selected date is outside the window", () => {
    const anchoredDays = buildDateStrip('2027-01-02', 7, 7, '2026-12-30');
    expect(stripCenterIndex(anchoredDays, '2030-01-01')).toBe(4);
    expect(stripCenterIndex(anchoredDays, '2030-01-01')).toBe(
      anchoredDays.findIndex((day) => day.isToday),
    );
  });

  it('returns -1 when neither the selected date nor today is in the window', () => {
    const anchoredDays = buildDateStrip('2027-02-10', 7, 7, '2026-12-30');
    expect(stripCenterIndex(anchoredDays, '2030-01-01')).toBe(-1);
  });
});
