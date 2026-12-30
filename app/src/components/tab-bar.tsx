import { type Href, router, useSegments } from 'expo-router';
import { Pressable, StyleSheet, Text, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { useProgrammingTab } from '@/lib/extra-tab';
import { currentTab, type TabId, tabsFor, withoutEvent } from '@/lib/field-use';
import { useNotices } from '@/lib/use-notices';
import { useFieldUse } from '@/store/field-use';
import { t } from '@/strings';
import { space, useColors } from '@/theme';
import { haptics } from './haptics';
import { Icon, type IconName, useIconScale } from './icon';
import { Mark } from './mark';

// The screens behind the tabs, by address. Which of them has a tab depends on what the field is used for.
export const screens = ['field', 'match', 'score', 'event', 'more'] as const;

const icons = {
  field: 'field', match: 'match', programming: 'robot', score: 'score', event: 'event', more: 'more',
} as const satisfies Record<TabId, IconName>;

// The tabs, under the stop bar on a phone and at the side on an iPad.
export function TabBar({ side }: { side: boolean }) {
  const colors = useColors();
  const insets = useSafeAreaInsets();
  const segments = useSegments() as string[];
  const use = useFieldUse();
  const tabs = tabsFor(use, useProgrammingTab());
  const current = currentTab(segments, tabs);
  const { count: notices } = useNotices();
  const iconSize = side ? 28 : 24;
  // In points: a phone takes a percentage of the whole tab here, not of the icon, and the number is then off the screen.
  const badgeLeft = Math.round(iconSize * useIconScale() * 0.6);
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
        const name = tab === 'match' && withoutEvent(use) ? t.drive.title : t.tabs[tab];
        const fresh = tab === 'more' ? notices : 0;
        const color = on ? colors.brandText : colors.muted;
        return (
          <Pressable
            key={tab} testID={`tab.${tab}`} accessibilityRole="tab" accessibilityState={{ selected: on }}
            accessibilityLabel={fresh === 0 ? name : `${name}, ${fresh} new notice${fresh === 1 ? '' : 's'}`}
            onPress={() => {
              haptics.press();
              if (tab === 'programming') {
                if (on) {
                  router.dismissTo('/more/programming' as Href);
                } else {
                  router.navigate('/more/programming' as Href);
                }
              } else if ((on && segments[1] === tab && segments.length > 2) || (tab === 'more' && current === 'programming')) {
                router.dismissTo(`/${tab}`);
              } else {
                router.navigate(`/${tab}`);
              }
            }}
            style={side ? styles.sideTab : styles.tab}
          >
            <View>
              <Icon name={icons[tab]} color={color} size={iconSize} />
              {/* Over the icon, so that the tab keeps its size. Amber, as only the stop is red. */}
              {fresh > 0 && (
                <View testID="tab.more.notices" pointerEvents="none" style={[styles.badge, { left: badgeLeft, backgroundColor: colors.amber, borderColor: colors.panel }]}>
                  <Text maxFontSizeMultiplier={1} style={[styles.badgeText, { color: colors.panel }]}>{fresh > 9 ? '9+' : fresh}</Text>
                </View>
              )}
            </View>
            <Text maxFontSizeMultiplier={1.3} numberOfLines={1} style={[side ? styles.sideLabel : styles.label, { color, fontWeight: on ? '600' : '500' }]}>
              {name}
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
  badge: {
    position: 'absolute', top: -6, minWidth: 20, height: 20, borderRadius: 10, borderWidth: 2, paddingHorizontal: 3,
    alignItems: 'center', justifyContent: 'center',
  },
  badgeText: { fontSize: 11, lineHeight: 14, fontWeight: '700' },
  label: { fontSize: 11 },
  sideLabel: { fontSize: 14 },
});
