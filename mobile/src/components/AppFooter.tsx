import { Linking, Pressable, StyleSheet, Text, View } from 'react-native';

import { spacing, usePalette } from '../theme';

interface AppFooterProps {
  /** Public Mini Score website; opened in the browser. */
  websiteUrl: string;
  /** Optional creator tip page. The tip link is only rendered when non-empty. */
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
 * Quiet persistent footer with the two outbound links: the public scoreboard
 * website, and (only when configured) an optional "Tip the developer" page.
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
            accessibilityHint="Opens the tip page in your browser"
            onPress={() => openUrl(tipUrl)}
            hitSlop={8}
            style={({ pressed }) => [styles.linkButton, pressed && styles.pressed]}
          >
            <Text style={[styles.linkText, { color: palette.textSecondary }]}>
              Tip the developer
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
    alignItems: 'center',
    justifyContent: 'center',
    gap: spacing.xs,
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
  pressed: {
    opacity: 0.55,
  },
});
