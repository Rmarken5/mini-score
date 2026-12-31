import { fireEvent, render, screen } from '@testing-library/react-native';
import * as WebBrowser from 'expo-web-browser';
import { Linking } from 'react-native';

import { AppFooter } from '../AppFooter';

const openBrowserAsync = WebBrowser.openBrowserAsync as jest.Mock;

describe('AppFooter', () => {
  let openURL: jest.SpyInstance;

  beforeEach(() => {
    openURL = jest.spyOn(Linking, 'openURL').mockResolvedValue(true as never);
    openBrowserAsync.mockReset();
    openBrowserAsync.mockResolvedValue({ type: 'opened' });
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
    expect(openBrowserAsync).not.toHaveBeenCalled();
  });

  it('shows the tip button when configured and opens Ko-fi in an in-app browser tab', async () => {
    await render(
      <AppFooter websiteUrl="https://scores.example" tipUrl="https://ko-fi.com/example" />,
    );

    expect(screen.getByTestId('open-tip')).toBeOnTheScreen();
    expect(screen.getByText('♥ Tip the developer')).toBeOnTheScreen();

    await fireEvent.press(screen.getByLabelText('Tip the developer'));

    expect(openBrowserAsync).toHaveBeenCalledTimes(1);
    expect(openBrowserAsync).toHaveBeenCalledWith('https://ko-fi.com/example');
    expect(openURL).not.toHaveBeenCalled();
  });

  it('trims the tip URL before opening it', async () => {
    await render(
      <AppFooter websiteUrl="https://scores.example" tipUrl="  https://ko-fi.com/example  " />,
    );

    await fireEvent.press(screen.getByLabelText('Tip the developer'));

    expect(openBrowserAsync).toHaveBeenCalledWith('https://ko-fi.com/example');
  });

  it('falls back to the system browser when the in-app tab cannot open', async () => {
    openBrowserAsync.mockRejectedValueOnce(new Error('no custom tabs'));

    await render(
      <AppFooter websiteUrl="https://scores.example" tipUrl="https://ko-fi.com/example" />,
    );
    await fireEvent.press(screen.getByLabelText('Tip the developer'));

    expect(openBrowserAsync).toHaveBeenCalledWith('https://ko-fi.com/example');
    expect(openURL).toHaveBeenCalledTimes(1);
    expect(openURL).toHaveBeenCalledWith('https://ko-fi.com/example');
  });

  it('keeps the scoreboard alive when both the in-app tab and the fallback fail', async () => {
    openBrowserAsync.mockRejectedValueOnce(new Error('no custom tabs'));
    openURL.mockRejectedValueOnce(new Error('no browser'));

    await render(
      <AppFooter websiteUrl="https://scores.example" tipUrl="https://ko-fi.com/example" />,
    );
    await fireEvent.press(screen.getByLabelText('Tip the developer'));
    await Promise.resolve();

    expect(openBrowserAsync).toHaveBeenCalledTimes(1);
    expect(openURL).toHaveBeenCalledTimes(1);
    expect(screen.getByTestId('app-footer')).toBeOnTheScreen();
  });

  it('treats a blank tip URL as unconfigured and never opens an empty URL', async () => {
    await render(<AppFooter websiteUrl="" tipUrl="   " />);

    expect(screen.queryByTestId('open-tip')).toBeNull();
    await fireEvent.press(screen.getByTestId('open-website'));
    expect(openURL).not.toHaveBeenCalled();
    expect(openBrowserAsync).not.toHaveBeenCalled();
  });

  it('swallows browser launch failures without throwing', async () => {
    openURL.mockRejectedValueOnce(new Error('no browser'));

    await render(<AppFooter websiteUrl="https://scores.example" />);
    await fireEvent.press(screen.getByTestId('open-website'));

    expect(openURL).toHaveBeenCalledWith('https://scores.example');
  });
});