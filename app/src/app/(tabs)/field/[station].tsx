import { Stack, useLocalSearchParams } from 'expo-router';
import { View } from 'react-native';
import { stationSummary } from '@/components/match';
import { Button, Figure, List, Notice, Panel, Pill, Row, Screen, Section, Txt, useAction } from '@/components/ui';
import { matchState } from '@/lib/clock';
import { allianceOfStation } from '@/lib/scoring';
import { sentence } from '@/lib/words';
import { useAsk } from '@/store/dialog';
import { useClient, useLive, useMay } from '@/store/session';
import { useStopSheet } from '@/store/stop';
import { t } from '@/strings';
import { space } from '@/theme';

export default function StationScreen() {
  const { station: id } = useLocalSearchParams<{ station: string }>();
  const game = useLive('game');
  const status = useLive('arenaStatus');
  const time = useLive('matchTime');
  const client = useClient();
  const ask = useAsk();
  const { show } = useStopSheet();
  const mayRun = useMay('run_matches');
  const mayStop = useMay('stop');
  const { run, busy, error } = useAction();

  const station = status?.AllianceStations[id];
  const check = status?.StationChecks?.[id];
  const alliance = allianceOfStation(game, id);
  const conn = station?.DsConn;
  const summary = stationSummary(station, check);
  const name = t.stop.position(alliance?.name ?? '', id.slice(1));
  const team = station?.Team;
  const running = ['running', 'countdown'].includes(matchState(time));
  const yes = (on: boolean | undefined) => (
    { value: on ? t.station.connected : t.station.missing, valueTone: on ? 'good' as const : 'bad' as const }
  );
  const bypass = () => run('bypass', () => client.match('bypass', id, status?.MatchId));

  return (
    <Screen id="station">
      <Stack.Screen options={{ title: name }} />
      <Panel tint={alliance?.color}>
        <View style={{ flexDirection: 'row', alignItems: 'center', gap: space.m }}>
          <View style={{ flex: 1 }}>
            <Figure size={36}>{team?.Id ?? '–'}</Figure>
            {team?.Nickname ? <Txt tone="muted">{team.Nickname}</Txt> : null}
          </View>
          <Pill text={summary.text} tone={summary.tone} />
        </View>
      </Panel>
      {error !== null && <Notice text={error} />}
      {conn?.WrongStation ? <Notice text={t.station.wrongStation(conn.WrongStation)} /> : null}
      {check !== undefined && check.Items.length > 0 && (
        <Section title={t.station.checks}>
          <List>
            {check.Items.map((item) => (
              <Row
                key={item.Name} title={item.Name} icon={item.Ok ? 'check' : 'cross'} iconTone={item.Ok ? 'good' : 'bad'}
                detail={item.Detail === '' ? undefined : sentence(item.Detail)}
              />
            ))}
          </List>
        </Section>
      )}
      <Section title={t.station.links}>
        <List>
          <Row title={t.station.cable} icon="swap" {...yes(station?.Ethernet || conn?.DsLinked)} />
          <Row title={t.station.driverStation} icon="computer" {...yes(conn?.DsLinked)} />
          <Row title={t.station.radio} icon="radio" {...yes(conn?.RadioLinked || station?.WifiStatus.RadioLinked)} />
          <Row title={t.station.controller} icon="devices" {...yes(conn?.RioLinked)} />
          <Row title={t.station.code} icon="robot" {...yes(conn?.RobotLinked)} />
        </List>
      </Section>
      {conn?.RobotLinked && (
        <List>
          <Row title={t.station.battery} icon="battery" value={`${conn.BatteryVoltage.toFixed(2)} V`} />
          <Row title={t.station.tripTime} icon="timer" value={`${conn.DsRobotTripTimeMs} ms`} />
          <Row title={t.station.lost} icon="noWifi" value={String(conn.MissedPacketCount)} />
          {station!.WifiStatus.SignalNoiseRatio > 0 && (
            <Row
              title={t.station.signal} icon="radio"
              value={`${station!.WifiStatus.SignalNoiseRatio} dB, ${station!.WifiStatus.MBits.toFixed(1)} Mbit/s`}
            />
          )}
        </List>
      )}
      {mayRun && (
        <Section note={running ? t.station.bypassNoteRunning : t.station.bypassNote}>
          <Button
            title={station?.Bypass ? t.station.unbypass : t.station.bypass} busy={busy === 'bypass'} testID="station.bypass"
            onPress={() => (running && !station?.Bypass
              ? ask({
                title: t.station.bypassAsk(team?.Id ?? 0), text: t.station.bypassAskText, confirm: t.station.bypass,
                danger: true, onConfirm: bypass,
              })
              : bypass())}
          />
        </Section>
      )}
      {mayStop && <Button title={t.station.stopRobot} kind="danger" icon="stop" onPress={show} testID="station.stop" />}
      {station?.AStop && !station.EStop && !running && mayStop && (
        <Button
          title={t.station.releaseAstop} busy={busy === 'release'} testID="station.release"
          onPress={() => run('release', () => client.stop(id, 'astop_release'))}
        />
      )}
    </Screen>
  );
}
