import { fireEvent, render, screen } from '@testing-library/react-native';
import { StyleSheet } from 'react-native';

import { DateStrip } from '../DateStrip';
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
});
