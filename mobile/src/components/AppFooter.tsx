import * as WebBrowser from 'expo-web-browser';
import { Linking, Pressable, StyleSheet, Text, View } from 'react-native';

import { radius, spacing, usePalette } from '../theme';

interface AppFooterProps {
  /** Public Mini Score website; opened in the browser. */
  websiteUrl: string;
  /** Optional creator tip page (Ko-fi). The tip button is only rendered when non-empty. */
  tipUrl?: string;
  bottomInset?: number;
}

function openUrl(url: string): void {
  if (!url) {
    return;
  }
  void Linking.openURL(url).catch(() => {
    // Browser launch failures are non-fatal; the scoreboard keeps working.
  });
}

/**
 * Tip pages open in an in-app browser tab (Chrome Custom Tabs on Android,
 * SFSafariViewController on iOS) so paying takes as few steps as possible and
 * Back returns straight to the scoreboard. If the tab cannot launch, fall back
 * to the system browser.
 */
function openTipPage(url: string): void {
  const target = url.trim();
  if (!target) {
    return;
  }
  void WebBrowser.openBrowserAsync(target).catch(() => {
    void Linking.openURL(target).catch(() => {
      // Opening the tip page is optional; failures never affect the scoreboard.
    });
  });
}

/**
 * Quiet persistent footer with the two outbound links: the public scoreboard
 * website, and (only when configured) the optional "Tip the developer" button
 * that opens a Ko-fi page in an in-app browser tab.
 */
export function AppFooter({ websiteUrl, tipUrl = '', bottomInset = 0 }: AppFooterProps) {
  const palette = usePalette();
  const showTip = tipUrl.trim() !== '';

  return (
    <View
      testID="app-footer"
      style={[styles.footer, { paddingBottom: Math.max(bottomInset, spacing.sm) }]}
    >
      <Pressable
        testID="open-website"
        accessibilityRole="link"
        accessibilityLabel="Open the Mini Score website"
        accessibilityHint="Opens the scoreboard website in your browser"
        onPress={() => openUrl(websiteUrl)}
        hitSlop={8}
        style={({ pressed }) => [styles.linkButton, pressed && styles.pressed]}
      >
        <Text style={[styles.linkText, { color: palette.textSecondary }]}>
          mini-score website ↗
        </Text>
      </Pressable>
      {showTip ? (
        <>
          <Text
            accessibilityElementsHidden
            importantForAccessibility="no"
            style={[styles.separator, { color: palette.textTertiary }]}
          >
            ·
          </Text>
          <Pressable
            testID="open-tip"
            accessibilityRole="link"
            accessibilityLabel="Tip the developer"
            accessibilityHint="Opens the Ko-fi tip page in an in-app browser tab"
            onPress={() => openTipPage(tipUrl)}
            hitSlop={8}
            style={({ pressed }) => [
              styles.tipButton,
              { backgroundColor: palette.accentSoft },
              pressed && styles.pressed,
            ]}
          >
            <Text style={[styles.tipText, { color: palette.accentText }]}>
              ♥ Tip the developer
            </Text>
          </Pressable>
        </>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  footer: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    alignItems: 'center',
    justifyContent: 'center',
    gap: spacing.xs,
    rowGap: spacing.xs,
    paddingTop: spacing.xs,
    paddingHorizontal: spacing.lg,
  },
  linkButton: {
    minHeight: 32,
    justifyContent: 'center',
    paddingHorizontal: spacing.xs,
  },
  linkText: {
    fontSize: 12,
    fontWeight: '600',
    letterSpacing: 0.1,
  },
  separator: {
    fontSize: 12,
  },
  tipButton: {
    minHeight: 30,
    justifyContent: 'center',
    borderRadius: radius.pill,
    paddingHorizontal: spacing.md - 2,
    paddingVertical: 4,
  },
  tipText: {
    fontSize: 12,
    fontWeight: '700',
    letterSpacing: 0.1,
  },
  pressed: {
    opacity: 0.55,
  },
});