import { fireEvent, render, screen } from '@testing-library/react-native';

import { DatePickerModal } from '../DatePickerModal';

const TODAY = '2026-12-30';

type PickerProps = React.ComponentProps<typeof DatePickerModal>;

function makeProps(overrides: Partial<PickerProps> = {}): PickerProps {
  return {
    visible: true,
    selectedDate: TODAY,
    today: TODAY,
    onSelect: jest.fn(),
    onClose: jest.fn(),
    ...overrides,
  };
}

async function renderPicker(overrides: Partial<PickerProps> = {}) {
  const props = makeProps(overrides);
  const result = await render(<DatePickerModal {...props} />);
  return { props, ...result };
}

function slots() {
  return screen.getAllByTestId(/^calendar-(day-|empty-cell$)/);
}

describe('DatePickerModal', () => {
  it('renders nothing while hidden', async () => {
    await renderPicker({ visible: false });

    expect(screen.queryByTestId('calendar-month-label')).toBeNull();
    expect(screen.queryByTestId('calendar-grid')).toBeNull();
    expect(screen.queryByTestId('calendar-today')).toBeNull();
  });

  it("opens on the selected date's month even when it is far from today", async () => {
    await renderPicker({ selectedDate: '2025-06-15', today: TODAY });

    expect(screen.getByTestId('calendar-month-label')).toHaveTextContent('June 2025');
    expect(screen.getByTestId('calendar-day-2025-06-15')).toBeSelected();
    expect(screen.queryByTestId('calendar-day-2026-12-30')).toBeNull();
    expect(screen.getAllByTestId(/^calendar-day-/)).toHaveLength(30);
    expect(screen.getAllByTestId('calendar-empty-cell')).toHaveLength(12);
  });

  it('lays out a fixed 6x7 grid with blank cells at the start and end of the month', async () => {
    // February 2027 starts on a Monday and has 28 days: one leading blank and
    // thirteen trailing blanks fill the 42-cell grid.
    await renderPicker({ selectedDate: '2027-02-10', today: TODAY });

    const cells = slots();
    expect(cells).toHaveLength(42);
    expect(cells[0]).toHaveProp('testID', 'calendar-empty-cell');
    expect(cells[1]).toHaveProp('testID', 'calendar-day-2027-02-01');
    expect(cells[28]).toHaveProp('testID', 'calendar-day-2027-02-28');
    for (const cell of cells.slice(29)) {
      expect(cell).toHaveProp('testID', 'calendar-empty-cell');
    }
    expect(screen.getAllByTestId(/^calendar-day-/)).toHaveLength(28);
    expect(screen.getAllByTestId('calendar-empty-cell')).toHaveLength(14);
    expect(screen.getByTestId('calendar-day-2027-02-01')).toHaveAccessibleName(
      'Monday, February 1, 2027',
    );
  });

  it('has no leading blanks when a month starts on Sunday', async () => {
    await renderPicker({ selectedDate: '2025-06-01', today: TODAY });

    const cells = slots();
    expect(cells).toHaveLength(42);
    expect(cells[0]).toHaveProp('testID', 'calendar-day-2025-06-01');
    expect(cells[29]).toHaveProp('testID', 'calendar-day-2025-06-30');
    expect(cells.slice(30).every((cell) => cell.props.testID === 'calendar-empty-cell')).toBe(true);
  });

  it('marks the selected day and gives today and other days accessible labels', async () => {
    await renderPicker({ selectedDate: '2026-12-31', today: TODAY });

    const selectedDay = screen.getByTestId('calendar-day-2026-12-31');
    expect(selectedDay).toBeSelected();
    expect(selectedDay).toHaveAccessibleName('Thursday, December 31, 2026');

    const todayDay = screen.getByTestId('calendar-day-2026-12-30');
    expect(todayDay).not.toBeSelected();
    expect(todayDay).toHaveAccessibleName('Today, Wednesday, December 30, 2026');

    const otherDay = screen.getByTestId('calendar-day-2026-12-29');
    expect(otherDay).not.toBeSelected();
    expect(otherDay).toHaveAccessibleName('Tuesday, December 29, 2026');

    expect(screen.queryByLabelText('Today, Thursday, December 31, 2026')).toBeNull();
  });

  it('marks today as selected and labelled when today is the selected date', async () => {
    await renderPicker();

    const todayDay = screen.getByTestId('calendar-day-2026-12-30');
    expect(todayDay).toBeSelected();
    expect(todayDay).toHaveAccessibleName('Today, Wednesday, December 30, 2026');
    expect(screen.getByLabelText('Today, Wednesday, December 30, 2026')).toBe(todayDay);
    expect(screen.getByTestId('calendar-day-2026-12-31')).not.toBeSelected();

    // 31 days in December are laid out across the 42-cell grid.
    expect(screen.getAllByTestId(/^calendar-day-/)).toHaveLength(31);
    expect(screen.getAllByTestId('calendar-empty-cell')).toHaveLength(11);
  });

  it('navigates months with the previous/next buttons, rolling over years', async () => {
    const { props } = await renderPicker();

    const label = screen.getByTestId('calendar-month-label');
    expect(label).toHaveTextContent('December 2026');

    await fireEvent.press(screen.getByLabelText('Next month'));
    expect(label).toHaveTextContent('January 2027');
    expect(screen.getByTestId('calendar-day-2027-01-01')).toBeOnTheScreen();
    expect(screen.queryByTestId('calendar-day-2026-12-30')).toBeNull();

    await fireEvent.press(screen.getByLabelText('Next month'));
    expect(label).toHaveTextContent('February 2027');

    await fireEvent.press(screen.getByLabelText('Previous month'));
    expect(label).toHaveTextContent('January 2027');
    await fireEvent.press(screen.getByLabelText('Previous month'));
    expect(label).toHaveTextContent('December 2026');
    await fireEvent.press(screen.getByLabelText('Previous month'));
    expect(label).toHaveTextContent('November 2026');

    // Walking back from January 2027 to December 2026 and beyond.
    await fireEvent.press(screen.getByLabelText('Previous month'));
    expect(label).toHaveTextContent('October 2026');

    // Month navigation never selects a date or closes the modal.
    expect(props.onSelect).not.toHaveBeenCalled();
    expect(props.onClose).not.toHaveBeenCalled();
  });

  it('rolls back from January to December of the previous year', async () => {
    // Start on January 2027 by selecting a date in that month.
    await renderPicker({ selectedDate: '2027-01-15', today: TODAY });

    expect(screen.getByTestId('calendar-month-label')).toHaveTextContent('January 2027');

    await fireEvent.press(screen.getByLabelText('Previous month'));
    expect(screen.getByTestId('calendar-month-label')).toHaveTextContent('December 2026');
    expect(screen.getByTestId('calendar-day-2026-12-31')).toBeOnTheScreen();
  });

  it('gives the month navigation buttons 44x44 hit areas', async () => {
    await renderPicker();

    for (const label of ['Previous month', 'Next month']) {
      const button = screen.getByLabelText(label);
      expect(button).toHaveStyle({ width: 44, height: 44 });
    }
  });

  it('calls onSelect with the date key of the pressed day', async () => {
    const { props } = await renderPicker();

    await fireEvent.press(screen.getByTestId('calendar-day-2026-12-23'));
    expect(props.onSelect).toHaveBeenCalledTimes(1);
    expect(props.onSelect).toHaveBeenLastCalledWith('2026-12-23');

    await fireEvent.press(screen.getByTestId('calendar-day-2026-12-30'));
    expect(props.onSelect).toHaveBeenCalledTimes(2);
    expect(props.onSelect).toHaveBeenLastCalledWith('2026-12-30');

    expect(props.onClose).not.toHaveBeenCalled();
  });

  it('selects today from the footer Today button', async () => {
    const { props } = await renderPicker({ selectedDate: '2025-06-15', today: TODAY });

    const todayButton = screen.getByTestId('calendar-today');
    expect(todayButton).toHaveAccessibleName('Today');

    await fireEvent.press(todayButton);

    expect(props.onSelect).toHaveBeenCalledTimes(1);
    expect(props.onSelect).toHaveBeenLastCalledWith(TODAY);
    expect(props.onClose).not.toHaveBeenCalled();
  });

  it('calls onClose from the Close button', async () => {
    const { props } = await renderPicker();

    const closeButton = screen.getByTestId('calendar-close');
    expect(closeButton).toHaveAccessibleName('Close');

    await fireEvent.press(closeButton);

    expect(props.onClose).toHaveBeenCalledTimes(1);
    expect(props.onSelect).not.toHaveBeenCalled();
  });

  it('calls onClose when the dimmed backdrop is pressed', async () => {
    const { props } = await renderPicker();

    await fireEvent.press(screen.getByTestId('calendar-backdrop'));

    expect(props.onClose).toHaveBeenCalledTimes(1);
    expect(props.onSelect).not.toHaveBeenCalled();
  });

  it('wires the hardware back button (onRequestClose) to onClose', async () => {
    const { props } = await renderPicker();

    const modal = screen.getByTestId('date-picker-modal');
    expect(modal.props.onRequestClose).toBe(props.onClose);

    await fireEvent(modal, 'requestClose');

    expect(props.onClose).toHaveBeenCalledTimes(1);
    expect(props.onSelect).not.toHaveBeenCalled();
  });

  it('resets the shown month to the selected date each time it reopens', async () => {
    const { props, rerender } = await renderPicker();

    await fireEvent.press(screen.getByLabelText('Next month'));
    await fireEvent.press(screen.getByLabelText('Next month'));
    expect(screen.getByTestId('calendar-month-label')).toHaveTextContent('February 2027');

    await rerender(<DatePickerModal {...props} visible={false} />);
    expect(screen.queryByTestId('calendar-month-label')).toBeNull();

    await rerender(<DatePickerModal {...props} visible />);
    expect(screen.getByTestId('calendar-month-label')).toHaveTextContent('December 2026');

    // Reopening on a newly selected date opens on that date's month instead.
    await rerender(<DatePickerModal {...props} visible={false} selectedDate="2025-03-10" />);
    await rerender(<DatePickerModal {...props} visible selectedDate="2025-03-10" />);
    expect(screen.getByTestId('calendar-month-label')).toHaveTextContent('March 2025');
    expect(screen.getByTestId('calendar-day-2025-03-10')).toBeSelected();
  });

  it("falls back to today's month when selectedDate is not a valid date key", async () => {
    await renderPicker({ selectedDate: 'not-a-date', today: TODAY });

    expect(screen.getByTestId('calendar-month-label')).toHaveTextContent('December 2026');
    expect(screen.getByTestId('calendar-day-2026-12-30')).not.toBeSelected();
    expect(screen.getByTestId('calendar-day-2026-12-30')).toHaveAccessibleName(
      'Today, Wednesday, December 30, 2026',
    );
  });
});
