import { fireEvent, render, screen } from '@testing-library/react-native';
import { Linking } from 'react-native';

import { AppFooter } from '../AppFooter';

describe('AppFooter', () => {
  let openURL: jest.SpyInstance;

  beforeEach(() => {
    openURL = jest.spyOn(Linking, 'openURL').mockResolvedValue(true as never);
  });

  afterEach(() => {
    openURL.mockRestore();
  });

  it('shows only the website link when no tip URL is configured', async () => {
    await render(<AppFooter websiteUrl="https://scores.example" />);

    expect(screen.getByTestId('open-website')).toBeOnTheScreen();
    expect(screen.getByText('mini-score website ↗')).toBeOnTheScreen();
    expect(screen.queryByTestId('open-tip')).toBeNull();
  });

  it('opens the website URL in the browser', async () => {
    await render(<AppFooter websiteUrl="https://scores.example" bottomInset={24} />);

    await fireEvent.press(screen.getByLabelText('Open the Mini Score website'));

    expect(openURL).toHaveBeenCalledTimes(1);
    expect(openURL).toHaveBeenCalledWith('https://scores.example');
  });

  it('shows the tip link when configured and opens the tip page', async () => {
    await render(<AppFooter websiteUrl="https://scores.example" tipUrl="https://tip.example" />);

    const tip = screen.getByLabelText('Tip the developer');
    expect(tip).toBeOnTheScreen();

    await fireEvent.press(tip);

    expect(openURL).toHaveBeenCalledTimes(1);
    expect(openURL).toHaveBeenCalledWith('https://tip.example');
  });

  it('treats a blank tip URL as unconfigured and never opens an empty URL', async () => {
    await render(<AppFooter websiteUrl="" tipUrl="   " />);

    expect(screen.queryByTestId('open-tip')).toBeNull();
    await fireEvent.press(screen.getByTestId('open-website'));
    expect(openURL).not.toHaveBeenCalled();
  });

  it('swallows browser launch failures without throwing', async () => {
    openURL.mockRejectedValueOnce(new Error('no browser'));

    await render(<AppFooter websiteUrl="https://scores.example" />);
    await fireEvent.press(screen.getByTestId('open-website'));

    expect(openURL).toHaveBeenCalledWith('https://scores.example');
  });
});
