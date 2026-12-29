// A clock that is read from an arm's length, and one big button that is pressed without looking.

import type { ReactNode } from 'react';
import { Pressable, StyleSheet, useWindowDimensions, View } from 'react-native';
import { radius, readableWidth, space, useColors } from '@/theme';
import { haptics } from './haptics';
import { Figure, Panel, type Tone, Txt, useWide } from './ui';

// As large as the width lets the digits be, and never so large that nothing fits under them.
function useClockSize(text: string): number {
  const { width, height } = useWindowDimensions();
  const room = Math.min(width - (useWide() ? 104 : 0), readableWidth) - 2 * space.l - 2 * space.m;
  const widths = [...text].reduce((sum, letter) => sum + (letter === ':' || letter === '.' ? 0.34 : 0.64), 0);
  return Math.floor(Math.max(56, Math.min(room / widths, height * (height < 700 ? 0.17 : 0.24), 200)));
}

export function BigClock({ text, label, heading, state, tone = 'muted', color, children, testID, timeID, stateID }: {
  text: string; label?: string; heading: string; state: string; tone?: Tone; color?: string; children?: ReactNode;
  testID?: string; timeID?: string; stateID?: string;
}) {
  return (
    <Panel style={styles.clock} testID={testID}>
      <Txt variant="heading" style={styles.middle}>{heading}</Txt>
      <Figure size={useClockSize(text)} maxGrowth={1} color={color} testID={timeID} label={label}>{text}</Figure>
      <Txt variant="small" tone={tone} style={[styles.middle, { fontWeight: '600' }]} testID={stateID}>{state}</Txt>
      {children}
    </Panel>
  );
}

// Low leaves room for a target over it, so that the button that ends the run stays in view. On a short screen the words
// stand beside the number for the same reason.
export function PressButton({ count, title, hint, disabled = false, low = false, onPress, testID, hintID }: {
  count: number; title: string; hint: string; disabled?: boolean; low?: boolean; onPress: () => void; testID: string; hintID?: string;
}) {
  const colors = useColors();
  const { height } = useWindowDimensions();
  const flat = height < 700;
  const least = flat ? (low || height < 600 ? 72 : 92) : Math.max(120, Math.min(280, height * 0.26) - (low ? 80 : 0));
  return (
    <Pressable
      testID={testID} accessibilityRole="button" accessibilityLabel={`${title}, ${count}`} disabled={disabled}
      onPress={() => { // Not as the finger comes down: that is also how a scroll begins.
        haptics.press();
        onPress();
      }}
      style={({ pressed }) => [
        styles.press, flat && styles.flat, { minHeight: least },
        { backgroundColor: colors.panel, borderColor: disabled ? colors.line : colors.brandFill },
        pressed && { backgroundColor: colors.brandSoft },
      ]}
    >
      <Figure size={flat ? 44 : 52}>{count}</Figure>
      <View style={flat ? styles.beside : styles.under}>
        <Txt variant="heading" style={!flat && styles.middle}>{title}</Txt>
        <Txt variant="small" tone="muted" style={!flat && styles.middle} testID={hintID}>{hint}</Txt>
      </View>
    </Pressable>
  );
}

// Two controls beside one another, each half as wide.
export const Pair = ({ children }: { children: ReactNode }) => <View style={styles.pair}>{children}</View>;

const styles = StyleSheet.create({
  clock: { alignItems: 'center', gap: space.xs, padding: space.m },
  middle: { textAlign: 'center' },
  press: { borderRadius: radius.l, borderWidth: 2, alignItems: 'center', justifyContent: 'center', padding: space.m, gap: space.xs },
  flat: { flexDirection: 'row', gap: space.m, paddingVertical: space.s },
  beside: { flexShrink: 1 },
  under: { gap: space.xs },
  pair: { flexDirection: 'row', gap: space.m },
});
