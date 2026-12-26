import { useColorScheme } from 'react-native';
import { type Colors, dark, light } from './colors';

export function useColors(): Colors {
  return useColorScheme() === 'light' ? light : dark;
}

export const space = { xs: 4, s: 8, m: 12, l: 16, xl: 24, xxl: 32 };
export const radius = { s: 8, m: 12, l: 16 };

// The narrowest thing a finger must hit, and that of a control somebody presses in a hurry.
export const target = { normal: 44, urgent: 56 };

// From this width on, the tabs stand at the side and lists get a second column.
export const wideFrom = 768;
export const readableWidth = 720;

export type { Colors };
