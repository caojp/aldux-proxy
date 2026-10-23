export enum ThemeMode {
  SYSTEM = 'system',
  DARK = 'dark',
  LIGHT = 'light'
}

export interface ColorPalette {
  appBg: string;
  cardBg: string;
  cardBorder: string;
  textPrimary: string;
  textSecondary: string;
  textMuted: string;
  accent: string;
  accentSoft: string;
  warn: string;
  danger: string;
  info: string;
}

const LIGHT: ColorPalette = {
  appBg: '#F5F6F8',
  cardBg: '#FFFFFF',
  cardBorder: '#E5E7EB',
  textPrimary: '#111827',
  textSecondary: '#6B7280',
  textMuted: '#9CA3AF',
  accent: '#059669',
  accentSoft: '#D1FAE5',
  warn: '#F59E0B',
  danger: '#EF4444',
  info: '#22D3EE'
};

const DARK: ColorPalette = {
  appBg: '#0F1115',
  cardBg: '#1F242E',
  cardBorder: '#2A2E38',
  textPrimary: '#E8ECF3',
  textSecondary: '#8A93A6',
  textMuted: '#5A6272',
  accent: '#34D399',
  accentSoft: '#064E3B',
  warn: '#FBBF24',
  danger: '#F87171',
  info: '#22D3EE'
};

export function palette(isDark: boolean): ColorPalette {
  return isDark ? DARK : LIGHT;
}
