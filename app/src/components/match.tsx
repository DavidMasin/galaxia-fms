// The match on the field: its clock and score, and its six stations.

import { StyleSheet, Text, useWindowDimensions, View } from 'react-native';
import type { ArenaStatus, GameView, Station, StationCheck } from '@/api/types';
import { clockText, countdownSeconds, currentPhase, matchState } from '@/lib/clock';
import { allianceOfStation } from '@/lib/scoring';
import { sentence } from '@/lib/words';
import { useLive } from '@/store/session';
import { t } from '@/strings';
import { space, useColors } from '@/theme';
import { Icon, type IconName } from './icon';
import { Figure, type Tone, Txt } from './ui';

export function useMatchId(): number | undefined {
  return useLive('matchLoad')?.Match.Id;
}

export function matchTitle(name: string | undefined): string {
  return name || t.match.none;
}

export function ClockPanel({ compact = false }: { compact?: boolean }) {
  const colors = useColors();
  const game = useLive('game');
  const time = useLive('matchTime');
  const load = useLive('matchLoad');
  const score = useLive('realtimeScore');
  const narrow = useWindowDimensions().width < 360;
  const state = matchState(time);
  const phase = currentPhase(game, time);
  const seconds = countdownSeconds(game, time);
  const robots = phase === null ? '' : phase.robots === 'auto' ? t.match.auto : phase.robots === 'teleop' ? t.match.teleop : t.match.pause;
  return (
    <View
      testID="match.clock" style={[styles.clock, { backgroundColor: colors.panel, borderColor: colors.line }]}
    >
      <View style={styles.clockHead}>
        <Txt variant="heading" maxFontSizeMultiplier={1.8} style={{ flexGrow: 1 }}>{matchTitle(load?.Match.LongName)}</Txt>
        <Txt variant="small" maxFontSizeMultiplier={1.8} tone={state === 'running' ? 'good' : 'muted'} style={{ fontWeight: '600' }} testID="match.state">
          {state === 'running' ? robots : t.match.states[state]}
        </Txt>
      </View>
      <View style={styles.scores}>
        <Score game={game} index={1} points={score?.alliances} size={compact ? 30 : 38} />
        <View style={{ flex: narrow ? 2.2 : 1.7, alignItems: 'center' }}>
          <Figure size={compact || narrow ? 40 : 52} testID="match.time" label={t.match.timeLabel(Math.floor(seconds / 60), seconds % 60)}>
            {clockText(seconds)}
          </Figure>
          {phase !== null && phase.name !== robots && <Txt variant="tiny" tone="muted" maxFontSizeMultiplier={1.5}>{phase.name}</Txt>}
        </View>
        <Score game={game} index={0} points={score?.alliances} size={compact ? 30 : 38} />
      </View>
    </View>
  );
}

function Score({ game, index, points, size }: {
  game: GameView | undefined; index: number; points: Record<string, { score: number }> | undefined; size: number;
}) {
  const alliance = game?.alliances[index];
  const score = alliance === undefined ? 0 : (points?.[alliance.id]?.score ?? 0);
  return (
    <View
      accessible accessibilityLabel={`${alliance?.name ?? ''} ${score}`}
      style={[styles.score, { backgroundColor: alliance?.color ?? '#637983' }]}
    >
      <Figure size={size} color="#ffffff">{score}</Figure>
      <Txt variant="tiny" maxFontSizeMultiplier={1.5} style={{ color: '#ffffff', fontWeight: '600' }}>{alliance?.name ?? ''}</Txt>
    </View>
  );
}

const lights: Record<string, Tone> = { green: 'good', red: 'bad' };

// What a station's robot needs, worst first, in a few words.
export function stationSummary(station: Station | undefined, check: StationCheck | undefined): { text: string; tone: Tone } {
  if (station === undefined) {
    return { text: '', tone: 'muted' };
  }
  if (station.EStop) {
    return { text: t.station.estop, tone: 'bad' };
  }
  if (station.AStop) {
    return { text: t.station.astop, tone: 'warn' };
  }
  if (station.Bypass) {
    return { text: t.station.bypassed, tone: 'muted' };
  }
  if (!station.Team) {
    return { text: t.station.noTeam, tone: 'muted' };
  }
  const missing = check?.Items.find((item) => !item.Ok);
  if (missing) {
    return { text: sentence(missing.Detail || missing.Name).replace(/\.$/, ''), tone: check?.Light === 'red' ? 'bad' : 'warn' };
  }
  if (station.DsConn?.Enabled) {
    return { text: t.station.enabled, tone: 'good' };
  }
  return station.DsConn?.RobotLinked ? { text: t.station.ready, tone: 'good' } : { text: t.station.notConnected, tone: 'bad' };
}

// What VoiceOver says for a station, whose line is mostly icons.
export function stationLabel(status: ArenaStatus | undefined, game: GameView | undefined, id: string): string {
  const station = status?.AllianceStations[id];
  const conn = station?.DsConn;
  const place = t.stop.position(allianceOfStation(game, id)?.name ?? '', id.slice(1));
  return [
    place, station?.Team ? String(station.Team.Id) : '', stationSummary(station, status?.StationChecks?.[id]).text,
    ...(station?.Team && !station.Bypass
      ? [t.station.link(t.station.driverStation, conn?.DsLinked), t.station.link(t.station.radio, conn?.RadioLinked), t.station.link(t.station.robot, conn?.RobotLinked)]
      : []),
    conn?.RobotLinked && conn.BatteryVoltage > 0 ? `${conn.BatteryVoltage.toFixed(1)} V` : '',
  ].filter(Boolean).join(', ');
}

// The team, its place and its state grow alike, so that the team stays the biggest.
const stationGrowth = 1.8;

export function StationLine({ id }: { id: string }) {
  const colors = useColors();
  const game = useLive('game');
  const status = useLive('arenaStatus');
  const station = status?.AllianceStations[id];
  const check = status?.StationChecks?.[id];
  const alliance = allianceOfStation(game, id);
  const conn = station?.DsConn;
  const summary = stationSummary(station, check);
  const wanted = Boolean(station?.Team) && !station?.Bypass;
  const volts = conn?.RobotLinked && conn.BatteryVoltage > 0 ? `${conn.BatteryVoltage.toFixed(1)} V` : '';
  return (
    <View style={styles.station}>
      <View style={[styles.stripe, { backgroundColor: alliance?.color ?? colors.line2 }]} />
      <View style={{ flex: 1, gap: 2 }}>
        <View style={styles.stationHead}>
          <Figure size={20} maxGrowth={stationGrowth} style={{ flexShrink: 0 }}>{station?.Team?.Id ?? '–'}</Figure>
          <Txt variant="tiny" tone="muted" maxFontSizeMultiplier={stationGrowth}>{t.stop.position(alliance?.name ?? '', id.slice(1))}</Txt>
        </View>
        <Txt variant="small" tone={summary.tone} maxFontSizeMultiplier={stationGrowth}>{summary.text}</Txt>
      </View>
      <View style={styles.links}>
        <Link icon="computer" on={conn?.DsLinked} wanted={wanted} />
        <Link icon="radio" on={conn?.RadioLinked || station?.WifiStatus.RadioLinked} wanted={wanted} />
        <Link icon="robot" on={conn?.RobotLinked} wanted={wanted} />
      </View>
      {volts !== '' && (
        <Txt
          variant="small" tone={conn!.BatteryVoltage < 11.5 ? 'warn' : 'muted'} maxFontSizeMultiplier={1.4}
          style={{ minWidth: 52, textAlign: 'right', fontVariant: ['tabular-nums'] }}
        >
          {volts}
        </Txt>
      )}
      {check !== undefined && <View style={[styles.lamp, { backgroundColor: toneOf(colors, lights[check.Light]) }]} />}
    </View>
  );
}

function toneOf(colors: ReturnType<typeof useColors>, tone: Tone | undefined): string {
  return tone === 'good' ? colors.green : tone === 'bad' ? colors.red : colors.line2;
}

// Linked, not linked, or not needed: said with a tick or a cross under the icon, not with its colour alone.
function Link({ icon, on, wanted }: { icon: IconName; on: boolean | undefined; wanted: boolean }) {
  const colors = useColors();
  const color = on ? colors.green : wanted ? colors.red : colors.faint;
  return (
    <View style={styles.link}>
      <Icon name={icon} size={18} color={color} />
      <Text allowFontScaling={false} style={[styles.linkMark, { color }]}>{on ? '✓' : wanted ? '✕' : '–'}</Text>
    </View>
  );
}

const styles = StyleSheet.create({
  clock: { borderRadius: 12, borderWidth: StyleSheet.hairlineWidth, padding: space.l, gap: space.m },
  clockHead: { flexDirection: 'row', flexWrap: 'wrap', alignItems: 'baseline', gap: space.s },
  scores: { flexDirection: 'row', alignItems: 'center', gap: space.s },
  score: { flex: 1, borderRadius: 8, alignItems: 'center', paddingVertical: space.s, paddingHorizontal: space.xs },
  station: {
    flexDirection: 'row', alignItems: 'center', gap: space.m, minHeight: 60, paddingVertical: space.s,
    paddingHorizontal: space.l,
  },
  stripe: { position: 'absolute', left: 0, top: 0, bottom: 0, width: 5 },
  stationHead: { flexDirection: 'row', alignItems: 'baseline', gap: space.s },
  links: { flexDirection: 'row', gap: space.s },
  link: { alignItems: 'center', minWidth: 20 },
  linkMark: { fontSize: 12, lineHeight: 14, fontWeight: '700' },
  lamp: { width: 10, height: 10, borderRadius: 5 },
});
