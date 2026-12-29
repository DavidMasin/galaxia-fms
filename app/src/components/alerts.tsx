import { router } from 'expo-router';
import { useEffect, useRef, useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import { type Alert, isOver, newAlerts, type Snapshot } from '@/lib/alerts';
import { usePhoneNotices } from '@/lib/use-notices';
import { useLive, useOnline, useSession } from '@/store/session';
import { t } from '@/strings';
import { space, target, useColors } from '@/theme';
import { haptics } from './haptics';
import { Icon } from './icon';
import { Txt } from './ui';

const showForMs = 12000;

// The newest alerts, over the stop bar on every screen. The stop bar does not move when one comes.
export function Alerts() {
  const colors = useColors();
  const { account } = useSession();
  const { online } = useOnline();
  const status = useLive('arenaStatus');
  const faults = useLive('deviceFaults');
  const queue = useLive('practiceQueue');
  const computers = useLive('computers');
  const robot = useLive('robot');
  const notices = useLive('notices');
  usePhoneNotices();
  const [alerts, setAlerts] = useState<(Alert & { at: number })[]>([]);
  const before = useRef<Snapshot>({});
  const team = account?.team ?? 0;
  useEffect(() => {
    if (!online) {
      // What changed while nothing was heard may be long over.
      before.current = {};
      return;
    }
    const now = { status, faults, queue, computers, robot, notices };
    const added = newAlerts(before.current, now, team);
    before.current = now;
    if (added.length > 0) {
      haptics.bad();
    }
    setAlerts((shown) => {
      const kept = shown.filter((alert) => !isOver(alert, status, computers, notices) && !added.some((one) => one.key === alert.key));
      return added.length === 0 && kept.length === shown.length
        ? shown : [...added.map((alert) => ({ ...alert, at: Date.now() })), ...kept].slice(0, 2);
    });
  }, [online, status, faults, queue, computers, robot, notices, team]);
  useEffect(() => {
    if (alerts.length === 0) {
      return undefined;
    }
    const oldest = Math.min(...alerts.map((alert) => alert.at));
    const timer = setTimeout(
      () => setAlerts((shown) => shown.filter((alert) => alert.at > oldest)), Math.max(0, oldest + showForMs - Date.now()),
    );
    return () => clearTimeout(timer);
  }, [alerts]);
  const close = (alert: Alert) => setAlerts((shown) => shown.filter((other) => other.key !== alert.key));
  return alerts.map((alert) => {
    const color = alert.bad ? colors.amber : colors.brandText;
    return (
      <View key={alert.key} style={[styles.alert, { backgroundColor: colors.panel2, borderTopColor: color }]}>
        <Pressable
          testID="alert" accessibilityRole="alert" accessibilityLiveRegion="assertive" style={styles.text}
          onPress={() => {
            close(alert);
            router.navigate(alert.page);
          }}
        >
          <Icon name={alert.bad ? 'warning' : 'info'} color={color} />
          <Txt variant="small" style={{ flex: 1, fontWeight: '600' }} numberOfLines={2}>{alert.text}</Txt>
        </Pressable>
        <Pressable
          testID="alert.close" accessibilityRole="button" accessibilityLabel={t.alerts.close} style={styles.close}
          onPress={() => close(alert)}
        >
          <Icon name="close" size={18} color={colors.muted} />
        </Pressable>
      </View>
    );
  });
}

const styles = StyleSheet.create({
  alert: { flexDirection: 'row', borderTopWidth: 2 },
  text: {
    flex: 1, flexDirection: 'row', alignItems: 'center', gap: space.m, minHeight: target.normal, paddingVertical: space.s,
    paddingLeft: space.l,
  },
  close: { width: target.urgent, minHeight: target.normal, alignItems: 'center', justifyContent: 'center' },
});
