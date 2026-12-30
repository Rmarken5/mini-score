import { useColorScheme } from 'react-native';

export interface Palette {
  background: string;
  surface: string;
  surfaceMuted: string;
  border: string;
  divider: string;
  text: string;
  textSecondary: string;
  textTertiary: string;
  /** Fill colour for selected chips and primary buttons. */
  accent: string;
  /** Accent colour that is safe to use as text on `background`/`surface`. */
  accentText: string;
  accentSoft: string;
  onAccent: string;
  live: string;
  liveSoft: string;
  warn: string;
  warnSoft: string;
  danger: string;
  dangerSoft: string;
  tabTrack: string;
  tabActive: string;
  skeleton: string;
  skeletonHighlight: string;
}

export const lightPalette: Palette = {
  background: '#F6F5F1',
  surface: '#FFFFFF',
  surfaceMuted: '#EFEDE7',
  border: '#E3E0D8',
  divider: '#EFEDE7',
  text: '#14181C',
  textSecondary: '#56606B',
  textTertiary: '#88919B',
  accent: '#1E6B4E',
  accentText: '#1E6B4E',
  accentSoft: '#E2EEE7',
  onAccent: '#FFFFFF',
  live: '#C2402F',
  liveSoft: '#FAE8E4',
  warn: '#9A6412',
  warnSoft: '#F8EFDC',
  danger: '#B3261E',
  dangerSoft: '#FAE5E3',
  tabTrack: '#EAE7DF',
  tabActive: '#FFFFFF',
  skeleton: '#E7E4DC',
  skeletonHighlight: '#F1EFE9',
};

export const darkPalette: Palette = {
  background: '#0E1114',
  surface: '#171B20',
  surfaceMuted: '#1F252C',
  border: '#28303A',
  divider: '#222932',
  text: '#F1F3F5',
  textSecondary: '#A5AFBA',
  textTertiary: '#7B8590',
  accent: '#2F7E5C',
  accentText: '#79C29D',
  accentSoft: '#1A2F25',
  onAccent: '#FFFFFF',
  live: '#F07A6C',
  liveSoft: '#3B201D',
  warn: '#E0A84A',
  warnSoft: '#352A18',
  danger: '#F08A80',
  dangerSoft: '#3A2020',
  tabTrack: '#1D232A',
  tabActive: '#2A323C',
  skeleton: '#1E242B',
  skeletonHighlight: '#262E37',
};

export const palettes = {
  light: lightPalette,
  dark: darkPalette,
} as const;

export type PaletteName = keyof typeof palettes;

/** Resolves the active palette from the system colour scheme (defaults to light). */
export function usePalette(): Palette {
  const scheme = useColorScheme();
  return scheme === 'dark' ? darkPalette : lightPalette;
}

export const spacing = {
  xs: 4,
  sm: 8,
  md: 12,
  lg: 16,
  xl: 24,
  xxl: 32,
} as const;

export const radius = {
  sm: 8,
  md: 12,
  lg: 16,
  pill: 999,
} as const;
