// The robot's side screen: the phone lies or stands beside the laptop and is read from a step away. Everything on it is
// what the robot said in the last two seconds, or else "not known". It only shows: nothing here enables or stops a robot.

import { useKeepAwake } from 'expo-keep-awake';
import { router, Stack, useFocusEffect } from 'expo-router';
import { useCallback, useState } from 'react';
import { StyleSheet, View } from 'react-native';
import type { RobotSeries } from '@/api/types';
import { Button, Empty, Figure, Notice, Panel, Screen, toneColor, Txt, useAction } from '@/components/ui';
import { ValueChart } from '@/components/value-chart';
import { short } from '@/lib/access';
import { batteryNow, isFresh, lasted, robotState } from '@/lib/programming';
import { batterySeconds, loadBatteryLine, loadSide, readChosen, type Side, type Tile, tilesOf } from '@/lib/side-screen';
import { useNow } from '@/lib/use-now';
import { sentence } from '@/lib/words';
import { useClient, useLive, useSession } from '@/store/session';
import { readSide } from '@/store/storage';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';
import { r } from '@/strings/app-robot';
import { space, useColors } from '@/theme';

export default function SideScreen() {
  const { field } = useSession();
  const id = field?.id ?? '';
  // undefined until the phone's own choice is read, again each time the screen comes back from choosing.
  const [kept, setKept] = useState<string | null | undefined>(undefined);
  useFocusEffect(useCallback(() => {
    let ended = false;
    readSide(id).catch(() => null).then((text) => !ended && setKept(text));
    return () => {
      ended = true;
    };
  }, [id]));
  const side = useRequest<Side | null | undefined>(async (client) => (kept === undefined ? undefined : loadSide(client, kept)), `side-${id}-${kept}`, 500);
  return (
    <Screen id="live" wide>
      <Stack.Screen options={{ title: r.side.title }} />
      {side.data == null || kept === undefined
        ? <Empty text={t.programming.older} loading={side.data === undefined} error={side.data === null ? null : side.error} onRetry={side.reload} testID="live.none" />
        : <Shown side={side.data} chosen={readChosen(kept, side.data.pins)} error={side.error} />}
    </Screen>
  );
}

function Shown({ side, chosen, error }: { side: Side; chosen: string[]; error: string | null }) {
  useKeepAwake();
  const now = useNow(250);
  const colors = useColors();
  const status = useLive('arenaStatus');
  const { robot } = side;
  const fresh = isFresh(robot, now);
  const state = robotState(robot, now);
  const battery = batteryNow(robot, now);
  const line = useRequest<RobotSeries | null>(async (client) => (robot.connected ? loadBatteryLine(client) : null), `battery-line-${robot.connected}`, 2000);
  const over = fresh ? (robot.limits ?? []).filter((limit) => limit.over) : [];
  const alerts = fresh ? (robot.alerts ?? []) : [];
  return (
    <>
      <View style={styles.wrap} testID="live.values">
        <Panel style={styles.head} testID="live.state">
          {/* The mode goes on a line of its own where it has no room, as it must never be cut. */}
          <View style={styles.words}>
            {state.text.split(', ').map((word, index) => <Figure key={index} size={index === 0 ? 40 : 28} color={toneColor(colors, state.tone)}>{word}</Figure>)}
          </View>
          <Txt variant="tiny" tone="muted">
            {`${robot.team > 0 ? t.programming.team(robot.team) : t.programming.robot}. ${fresh ? t.programming.saysRobot : sentence(robot.resting ? t.programming.resting : robot.problem || t.programming.oldText)}`}
          </Txt>
          {status?.DriverStationsInControl && <Txt variant="small">{t.programming.stopAtDriverStation}</Txt>}
        </Panel>
        <Big id="live.battery" title={t.programming.battery} text={battery === null ? null : battery.toFixed(1)} unit="V" />
        {tilesOf(side, chosen, now).map(({ item, ...tile }) => <Big key={item} id={`live.value.${item}`} {...tile} />)}
      </View>
      {chosen.length === 0 && <Txt variant="small" tone="muted" testID="live.nothing">{r.side.nothing}</Txt>}
      <MarkNow />
      <Button small title={r.side.choose} icon="settings" testID="live.choose" onPress={() => router.push('/more/programming/choose')} />
      {line.data != null && robot.heardAt !== null && (
        <ValueChart
          series={line.data} title={r.side.lastMinute} from={-batterySeconds} to={0} end={fresh ? 0 : (robot.heardAt - now) / 1000}
          floor={8} ceiling={13} testID="live.batteryLine"
        />
      )}
      {/* What comes and goes stands below the buttons, so that nothing moves them. */}
      {error !== null && <Notice text={error} testID="live.error" />}
      {over.map((limit) => <Notice key={limit.id} tone="warn" title={limit.name} text={t.programming.look} />)}
      {alerts.map((alert) => <Notice key={`${alert.level} ${alert.text}`} tone={alert.level === 'error' ? 'bad' : alert.level === 'warning' ? 'warn' : 'muted'} text={sentence(short(alert.text, 200))} />)}
    </>
  );
}

// One line for each, so that as many as can be read from a step away stand above the stop bar of a small phone.
function Big({ id, title, detail = '', text, unit, over = false }: Omit<Tile, 'item' | 'detail' | 'over'> & { id: string; detail?: string; over?: boolean }) {
  const colors = useColors();
  const shown = text ?? t.programming.notKnown;
  return (
    <Panel style={styles.tile} tint={over ? colors.amber : undefined} testID={id}>
      <View style={{ flex: 2 }}>
        <Txt variant="small" numberOfLines={2} maxFontSizeMultiplier={1.5} style={{ fontWeight: '600' }}>{title}</Txt>
        <Txt variant="tiny" tone={over ? 'warn' : 'muted'} numberOfLines={1} maxFontSizeMultiplier={1.3}>
          {[over ? r.side.overLimit : '', text === null ? '' : unit, detail].filter(Boolean).join(', ')}
        </Txt>
      </View>
      {/* Words are too long for big digits. */}
      <Figure size={shown.length > 8 ? 24 : 46} color={text === null ? colors.muted : over ? colors.amber : undefined} style={{ flex: 3, textAlign: 'right' }}>{shown}</Figure>
    </Panel>
  );
}

function MarkNow() {
  const client = useClient();
  const { run, busy, error } = useAction();
  const [said, setSaid] = useState<string | null>(null);
  return (
    <View style={{ gap: space.s }}>
      <Button
        title={t.programming.mark} icon="flag" busy={busy !== null} testID="live.mark" style={{ minHeight: 64 }}
        onPress={() => run('mark', async () => {
          setSaid(null);
          const { at } = await client.post<{ at: number }>('/api/v1/robot/marks', { text: '' });
          setSaid(r.side.marked(lasted(at)));
        })}
      />
      {/* Always there, so that the buttons below stay where they are. */}
      <Txt variant="tiny" tone={error !== null ? 'bad' : 'muted'} testID="live.marked">{error ?? said ?? r.side.markHint}</Txt>
    </View>
  );
}

const styles = StyleSheet.create({
  wrap: { flexDirection: 'row', flexWrap: 'wrap', gap: space.s },
  words: { flexDirection: 'row', flexWrap: 'wrap', alignItems: 'baseline', columnGap: space.m },
  head: { flexGrow: 1, flexBasis: 240, paddingVertical: space.m, gap: 0 },
  tile: { flexGrow: 1, flexBasis: 240, flexDirection: 'row', alignItems: 'center', paddingVertical: space.s, minHeight: 64 },
});
