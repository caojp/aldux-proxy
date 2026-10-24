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
  success: string;
}

const LIGHT: ColorPalette = {
  appBg: '#F8F9FC',
  cardBg: '#FFFFFF',
  cardBorder: '#EDEEF3',
  textPrimary: '#1A1A2E',
  textSecondary: '#6B7280',
  textMuted: '#9CA3AF',
  accent: '#6366F1',
  accentSoft: '#EEF2FF',
  warn: '#F59E0B',
  danger: '#EF4444',
  info: '#06B6D4',
  success: '#10B981'
};

const DARK: ColorPalette = {
  appBg: '#0F1115',
  cardBg: '#1A1A26',
  cardBorder: '#2A2A38',
  textPrimary: '#F0F0F5',
  textSecondary: '#9A9AB0',
  textMuted: '#5A5A70',
  accent: '#818CF8',
  accentSoft: '#312E81',
  warn: '#FBBF24',
  danger: '#F87171',
  info: '#22D3EE',
  success: '#34D399'
};

export function palette(isDark: boolean): ColorPalette {
  return isDark ? DARK : LIGHT;
}
