import { router, useSegments } from 'expo-router';
import { Pressable, StyleSheet, Text, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { t } from '@/strings';
import { space, useColors } from '@/theme';
import { haptics } from './haptics';
import { Icon, type IconName } from './icon';
import { Mark } from './mark';

export const tabs = ['field', 'match', 'score', 'event', 'more'] as const satisfies readonly IconName[];

// The tabs, under the stop bar on a phone and at the side on an iPad.
export function TabBar({ side }: { side: boolean }) {
  const colors = useColors();
  const insets = useSafeAreaInsets();
  const segments = useSegments() as string[];
  const current = segments[1] ?? 'field';
  return (
    <View
      accessibilityRole="tablist"
      style={[
        { backgroundColor: colors.panel, borderColor: colors.line },
        side
          ? [styles.side, { paddingTop: insets.top + space.l, paddingLeft: insets.left }]
          : [styles.bottom, { paddingBottom: insets.bottom }],
      ]}
    >
      {side && <View style={{ alignItems: 'center', paddingBottom: space.m }}><Mark size={48} /></View>}
      {tabs.map((tab) => {
        const on = tab === current;
        const color = on ? colors.brandText : colors.muted;
        return (
          <Pressable
            key={tab} testID={`tab.${tab}`} accessibilityRole="tab" accessibilityState={{ selected: on }}
            accessibilityLabel={t.tabs[tab]}
            onPress={() => {
              haptics.press();
              if (on && segments.length > 2) {
                router.dismissTo(`/${tab}`);
              } else {
                router.navigate(`/${tab}`);
              }
            }}
            style={side ? styles.sideTab : styles.tab}
          >
            <Icon name={tab} color={color} size={side ? 28 : 24} />
            <Text maxFontSizeMultiplier={1.3} numberOfLines={1} style={[side ? styles.sideLabel : styles.label, { color, fontWeight: on ? '600' : '500' }]}>
              {t.tabs[tab]}
            </Text>
          </Pressable>
        );
      })}
    </View>
  );
}

const styles = StyleSheet.create({
  bottom: { flexDirection: 'row', borderTopWidth: StyleSheet.hairlineWidth },
  side: { borderRightWidth: StyleSheet.hairlineWidth, width: 104, gap: space.s },
  tab: { flex: 1, minHeight: 50, alignItems: 'center', justifyContent: 'center', gap: 2, paddingTop: 6 },
  sideTab: { minHeight: 72, alignItems: 'center', justifyContent: 'center', gap: 4 },
  label: { fontSize: 11 },
  sideLabel: { fontSize: 14 },
});
