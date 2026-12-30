import { Pressable, StyleSheet, Text, View } from 'react-native';

import { LEAGUES, type League } from '../api/types';
import { radius, spacing, usePalette } from '../theme';

const LABELS: Record<League, string> = {
  nfl: 'NFL',
  mlb: 'MLB',
};

interface LeagueTabsProps {
  value: League;
  onChange: (league: League) => void;
}

/** Segmented NFL | MLB control. Selection is local screen state; there is no navigation. */
export function LeagueTabs({ value, onChange }: LeagueTabsProps) {
  const palette = usePalette();

  return (
    <View
      accessibilityRole="tablist"
      style={[styles.track, { backgroundColor: palette.tabTrack, borderColor: palette.border }]}
    >
      {LEAGUES.map((league) => {
        const selected = league === value;
        return (
          <Pressable
            key={league}
            testID={`league-tab-${league}`}
            accessibilityRole="tab"
            accessibilityLabel={`${LABELS[league]} scores`}
            accessibilityState={{ selected }}
            onPress={() => onChange(league)}
            hitSlop={4}
            style={({ pressed }) => [
              styles.tab,
              selected && { backgroundColor: palette.tabActive, borderColor: palette.border },
              pressed && !selected && styles.pressed,
            ]}
          >
            <Text
              style={[
                styles.label,
                { color: selected ? palette.text : palette.textSecondary },
                selected && styles.labelSelected,
              ]}
            >
              {LABELS[league]}
            </Text>
          </Pressable>
        );
      })}
    </View>
  );
}

const styles = StyleSheet.create({
  track: {
    flexDirection: 'row',
    borderRadius: radius.md,
    borderWidth: StyleSheet.hairlineWidth,
    padding: 3,
    height: 42,
  },
  tab: {
    flex: 1,
    borderRadius: radius.md - 3,
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: 'transparent',
    alignItems: 'center',
    justifyContent: 'center',
    paddingHorizontal: spacing.md,
  },
  pressed: {
    opacity: 0.6,
  },
  label: {
    fontSize: 13,
    fontWeight: '600',
    letterSpacing: 1.2,
  },
  labelSelected: {
    fontWeight: '800',
  },
});
