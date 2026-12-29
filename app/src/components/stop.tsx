// The stop: a bar on every screen, and the sheet it opens. The first tap opens the sheet without asking the field
// anything; the second one stops. It says "stopped" only when the field's computer has said so.

import { useEffect, useRef, useState } from 'react';
import { ActivityIndicator, Pressable, ScrollView, StyleSheet, Text, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { allianceOfStation } from '@/lib/scoring';
import { may, stoppableStations } from '@/lib/permissions';
import { sendStop, sheetTakesPresses, stopTimeoutMs, type StopKind, type StopResult, withPractice } from '@/lib/stop';
import { matchState } from '@/lib/clock';
import { useClient, useLive, useOnline, useSession } from '@/store/session';
import { useStopSheet } from '@/store/stop';
import { t } from '@/strings';
import { radius, space, target, useColors } from '@/theme';
import { haptics } from './haptics';
import { Icon } from './icon';
import { Button, Choices, Txt } from './ui';

const allStations = ['R1', 'R2', 'R3', 'B1', 'B2', 'B3'];

function useStopRights() {
  const { permissions, account } = useSession();
  const game = useLive('game');
  const status = useLive('arenaStatus');
  const teams: Record<string, number> = {};
  for (const station of game?.stations ?? allStations) {
    teams[station] = status?.AllianceStations[station]?.Team?.Id ?? 0;
  }
  return {
    whole: may(permissions, 'stop'), stations: stoppableStations(permissions, account?.team ?? 0, teams), teams,
  };
}

export function StopBar() {
  const { show } = useStopSheet();
  const { live, permissions } = useSession();
  const { online } = useOnline();
  const status = useLive('arenaStatus');
  const practice = useLive('practice');
  if (live === null || !(may(permissions, 'stop') || may(permissions, 'stop_own'))) {
    return null;
  }
  // In the field's normal mode too no stop of Galaxia reaches a robot; only the practice says that.
  // Until the field has told how it stands, the bar must not look as if it could stop anything.
  const text = !online || status === undefined ? t.stop.barLost : status?.DriverStationsInControl || practice?.robotsHeld === false ? t.stop.barDriverStations : null;
  return (
    <Pressable
      testID="stop.bar" accessibilityRole="button" accessibilityLabel={`${t.stop.bar}. ${text ?? t.stop.barHint}`}
      onPressIn={show} onPress={show}
      style={({ pressed }) => [styles.bar, pressed && { opacity: 0.8 }]}
    >
      <Icon name="stop" color="#ffffff" size={24} />
      <View style={{ flexShrink: 1 }}>
        <Text style={styles.barTitle} maxFontSizeMultiplier={1.6}>{t.stop.bar}</Text>
        {text !== null && <Text testID="stop.barWarning" style={styles.barText}>{text}</Text>}
      </View>
    </Pressable>
  );
}

// again is for a stop that was asked for on the NOT STOPPED screen, which stays until the field confirms one.
type Shown = { target: string; kind: StopKind; result: StopResult | null; again: boolean } | null;

const isGood = (result: StopResult) => result.outcome === 'stopped' || result.outcome === 'released';

export function StopSheet() {
  const { open } = useStopSheet();
  return open ? <OpenSheet /> : null;
}

function OpenSheet() {
  const { hide } = useStopSheet();
  const client = useClient();
  const colors = useColors();
  const insets = useSafeAreaInsets();
  const game = useLive('game');
  const time = useLive('matchTime');
  const status = useLive('arenaStatus');
  const held = useRef<boolean | undefined>(undefined);
  held.current = useLive('practice')?.robotsHeld;
  const { online } = useOnline();
  const { whole, stations, teams } = useStopRights();
  const [chosen, setKind] = useState<'estop' | 'astop'>('estop');
  const [shown, setShown] = useState<Shown>(null);
  const turn = useRef(0);
  // When the buttons came to where they are now: at the opening, and when NOT STOPPED takes their place or gives it back.
  const settledAt = useRef(Date.now());
  const settled = () => sheetTakesPresses(settledAt.current, Date.now());
  // What the field confirmed before the connection was lost must not hide that it is lost. It is back with the
  // connection: somebody who looks up only then has to see that the stop was confirmed.
  const [outdated, setOutdated] = useState(false);
  useEffect(() => setOutdated(!online), [online]);
  // A stop of the match before says nothing about the one that starts now. After a break the app may have missed that
  // start, and sees only that the match is another one or that its clock is back.
  const running = matchState(time) === 'running';
  const clock = { running, seconds: time?.MatchTimeSec ?? 0, match: status?.MatchId };
  const before = useRef(clock);
  useEffect(() => {
    const was = before.current;
    before.current = clock;
    if (clock.running && (!was.running || clock.seconds < was.seconds || clock.match !== was.match)) {
      setShown((now) => (now !== null && now.result !== null && isGood(now.result) ? null : now));
    }
  }); // After every render: it compares by itself.

  const stop = async (what: string, how: StopKind, again = false) => {
    if (!settled()) {
      return;
    }
    const mine = ++turn.current;
    haptics.heavy();
    setShown({ target: what, kind: how, result: null, again });
    const result = await sendStop(how, async (timeoutMs) => (
      withPractice(await client.stop(what, how, timeoutMs), held.current)
    ));
    if (mine === turn.current) {
      const good = isGood(result);
      if (good === again) {
        settledAt.current = Date.now();
      }
      setShown({ target: what, kind: how, result, again });
      setOutdated(false);
      if (good) {
        haptics.good();
      } else {
        haptics.bad();
      }
    }
  };

  if (shown !== null && (shown.result === null ? shown.again : !isGood(shown.result))) {
    return (
      <NotStopped
        shown={shown} onAgain={() => stop(shown.target, shown.kind, true)} onClose={() => settled() && hide()}
      />
    );
  }

  const phase = game?.phases[time?.PhaseIndex ?? -1];
  const autoIsOver = running && phase !== undefined && phase.robots === 'teleop';
  // The field refuses an A-stop once the autonomous period is over, and the robot has to stop all the same.
  const kind = autoIsOver ? 'estop' : chosen;
  const ordered = (game?.stations ?? allStations).filter((station) => stations.includes(station));
  return (
    <View
      testID="stop.sheet" accessibilityViewIsModal
      style={[styles.sheet, { backgroundColor: colors.bg, paddingTop: insets.top + space.s, paddingBottom: insets.bottom + space.s }]}
    >
      <View style={styles.head}>
        <SheetHead shown={outdated && shown?.result ? null : shown} />
        <Button title={t.close} onPress={hide} testID="stop.close" small />
      </View>
      <ScrollView contentContainerStyle={styles.sheetContent} bounces={false}>
        {whole && (
          <Pressable
            testID="stop.match" accessibilityRole="button" accessibilityLabel={t.stop.matchLabel}
            onPress={() => stop('match', 'estop')}
            style={({ pressed }) => [styles.match, pressed && { opacity: 0.75 }]}
          >
            <Text style={styles.matchText} maxFontSizeMultiplier={1.3}>{t.stop.match}</Text>
            <Text style={styles.matchDetail} maxFontSizeMultiplier={1.6}>{t.stop.matchDetail}</Text>
          </Pressable>
        )}
        {ordered.length > 0 && (
          <View style={{ gap: space.s }}>
            <Txt variant="heading" maxFontSizeMultiplier={1.3}>{whole ? t.stop.oneRobot : t.stop.ownRobot}</Txt>
            <View style={styles.stations}>
              {ordered.map((station) => {
                const alliance = allianceOfStation(game, station);
                const state = status?.AllianceStations[station];
                const done = state?.EStop || state?.AStop;
                return (
                  <Pressable
                    key={station} testID={`stop.${station}`} accessibilityRole="button"
                    accessibilityLabel={t.stop.stationLabel(alliance?.name ?? '', station, teams[station], kind === 'astop')}
                    onPress={() => stop(station, kind)}
                    style={({ pressed }) => [
                      styles.station, { backgroundColor: colors.panel, borderColor: colors.stop },
                      pressed && { backgroundColor: colors.stop },
                    ]}
                  >
                    <View style={[styles.side, { backgroundColor: alliance?.color ?? colors.line2 }]} />
                    <Text style={[styles.stationTeam, { color: colors.text }]} maxFontSizeMultiplier={1.6}>
                      {teams[station] || station}
                    </Text>
                    <Txt variant="tiny" tone={done ? 'bad' : 'muted'} maxFontSizeMultiplier={1.6}>
                      {done ? t.stop.isStopped : t.stop.position(alliance?.name ?? '', station.slice(1))}
                    </Txt>
                  </Pressable>
                );
              })}
            </View>
            {!autoIsOver && (
              <>
                <Txt variant="small" tone="muted" maxFontSizeMultiplier={1.3}>{t.stop.kindLabel}</Txt>
                <Choices
                  testID="stop.kind" label={t.stop.kindLabel} selected={kind} onSelect={setKind}
                  choices={[{ id: 'estop', name: t.stop.estop }, { id: 'astop', name: t.stop.astop }]}
                />
              </>
            )}
            <Txt variant="small" tone="muted">
              {kind === 'astop' ? t.stop.astopNote : t.stop.estopNote}
            </Txt>
          </View>
        )}
        <Txt variant="small" tone="muted">{t.stop.secondOnly}</Txt>
      </ScrollView>
    </View>
  );
}

function targetName(what: string): string {
  return what === 'match' ? t.stop.theMatch : t.stop.robotAt(what);
}

// What the sheet has to say stands in the place of its title, which keeps its size: a message that came between the
// buttons would push them away from under a finger.
function SheetHead({ shown }: { shown: Shown }) {
  const colors = useColors();
  const { online } = useOnline();
  // The stop for which the first try got no answer. Nobody is to wait for the other tries without knowing that.
  const [late, setLate] = useState<Shown>(null);
  useEffect(() => {
    if (shown !== null && shown.result === null && shown.kind !== 'astop_release') {
      const timer = setTimeout(() => setLate(shown), stopTimeoutMs);
      return () => clearTimeout(timer);
    }
  }, [shown]);
  if (shown === null) {
    return online
      ? <Txt variant="title" accessibilityRole="header" maxFontSizeMultiplier={1.3} style={{ flex: 1 }}>{t.stop.title}</Txt>
      : (
        <View testID="stop.lost" accessibilityLiveRegion="assertive" accessibilityRole="alert" style={styles.message}>
          <Icon name="warning" color={colors.red} size={28} />
          <Text
            style={[styles.messageText, { color: colors.text }]} numberOfLines={3} adjustsFontSizeToFit
            maxFontSizeMultiplier={1.2}
          >
            {t.stop.barLost}
          </Text>
        </View>
      );
  }
  const done = shown.result !== null;
  // A match that was just stopped is over too; a robot is only stopped by itself while a match runs.
  const idle = shown.result?.outcome === 'stopped' && (
    shown.result.state === 'pre_match' || (shown.target !== 'match' && !['countdown', 'in_match'].includes(shown.result.state))
  );
  const isLate = !done && late === shown;
  const text = !done ? t.stop.sending
    : shown.result?.outcome === 'released' ? t.stop.released : idle ? t.stop.nothingRuns : t.stop.stopped;
  return (
    <View
      testID={done ? 'stop.result' : 'stop.sending'} accessibilityLiveRegion="assertive" accessibilityRole="alert"
      style={styles.message}
    >
      {done ? <Icon name="check" color={colors.green} size={28} />
        : isLate ? <Icon name="warning" color={colors.red} size={28} /> : <ActivityIndicator color={colors.text} />}
      <Text
        style={[styles.messageText, { color: colors.text }]} numberOfLines={3} adjustsFontSizeToFit
        maxFontSizeMultiplier={1.2}
      >
        {isLate ? t.stop.noAnswerYet : idle ? text : `${targetName(shown.target)}. ${text}`}
      </Text>
    </View>
  );
}

function NotStopped({ shown, onAgain, onClose }: { shown: NonNullable<Shown>; onAgain: () => void; onClose: () => void }) {
  const insets = useSafeAreaInsets();
  const { result } = shown;
  // Neither this app nor the field's own button reaches a robot then, and trying again changes nothing.
  const elsewhere = result?.outcome === 'driver_stations';
  const why = result === null ? t.stop.sending : result.outcome === 'refused' ? result.reason
    : result.outcome === 'driver_stations' ? t.stop.whyDriverStations : t.stop.whyNoAnswer;
  return (
    <View
      testID="stop.failed" accessibilityViewIsModal accessibilityRole="alert" accessibilityLiveRegion="assertive"
      style={[styles.sheet, styles.failed, { paddingTop: insets.top + space.l, paddingBottom: insets.bottom + space.l }]}
    >
      <ScrollView contentContainerStyle={styles.failedContent}>
        <Icon name="warning" color="#ffffff" size={64} />
        <Text style={styles.failedTitle} maxFontSizeMultiplier={1.3}>{t.stop.notStopped}</Text>
        <Text style={styles.failedText}>{elsewhere ? t.stop.useDriverStation : t.stop.useFieldStop}</Text>
        <Text style={styles.failedWhy}>{targetName(shown.target)}. {why}</Text>
      </ScrollView>
      {!elsewhere && (
        <Pressable testID="stop.again" accessibilityRole="button" onPress={onAgain} style={styles.again}>
          <Text style={[styles.againText, { color: '#cf2a2a' }]}>{t.stop.again}</Text>
        </Pressable>
      )}
      <Pressable testID="stop.close" accessibilityRole="button" onPress={onClose} style={[styles.again, styles.outline]}>
        <Text style={styles.againText}>{t.close}</Text>
      </Pressable>
    </View>
  );
}

const styles = StyleSheet.create({
  bar: {
    minHeight: target.urgent, backgroundColor: '#cf2a2a', flexDirection: 'row', alignItems: 'center',
    justifyContent: 'center', gap: space.m, paddingHorizontal: space.l, paddingVertical: space.s,
  },
  barTitle: { color: '#ffffff', fontSize: 20, fontWeight: '700' },
  barText: { color: '#ffffff', fontSize: 14, lineHeight: 18 },
  sheet: { position: 'absolute', top: 0, right: 0, bottom: 0, left: 0, zIndex: 100 },
  // High enough for three lines at any text size.
  head: { height: 80, flexDirection: 'row', alignItems: 'center', gap: space.m, paddingHorizontal: space.l },
  sheetContent: {
    padding: space.l, paddingTop: space.s, gap: space.l, width: '100%', maxWidth: 640, alignSelf: 'center',
  },
  match: {
    minHeight: 120, borderRadius: radius.l, backgroundColor: '#cf2a2a', alignItems: 'center', justifyContent: 'center',
    padding: space.l,
  },
  matchText: { color: '#ffffff', fontSize: 34, fontWeight: '800', textAlign: 'center' },
  matchDetail: { color: '#ffffff', fontSize: 15, textAlign: 'center' },
  stations: { flexDirection: 'row', flexWrap: 'wrap', gap: space.s },
  station: {
    flexBasis: '30%', flexGrow: 1, minHeight: 76, borderRadius: radius.m, borderWidth: 2, alignItems: 'center',
    justifyContent: 'center', overflow: 'hidden', paddingVertical: space.m,
  },
  side: { position: 'absolute', left: 0, right: 0, top: 0, height: 6 },
  stationTeam: { fontSize: 22, fontWeight: '700', fontVariant: ['tabular-nums'] },
  message: { flex: 1, flexDirection: 'row', alignItems: 'center', gap: space.m },
  messageText: { flex: 1, fontSize: 16, lineHeight: 21, fontWeight: '600' },
  failed: { backgroundColor: '#cf2a2a', paddingHorizontal: space.xl, gap: space.m },
  failedContent: { flexGrow: 1, alignItems: 'center', justifyContent: 'center', gap: space.l },
  failedTitle: { color: '#ffffff', fontSize: 40, lineHeight: 46, fontWeight: '800', textAlign: 'center' },
  failedText: { color: '#ffffff', fontSize: 24, lineHeight: 30, fontWeight: '700', textAlign: 'center' },
  failedWhy: { color: '#ffffff', fontSize: 17, lineHeight: 23, textAlign: 'center' },
  again: {
    minHeight: 64, borderRadius: radius.m, backgroundColor: '#ffffff', alignItems: 'center', justifyContent: 'center',
    padding: space.m,
  },
  outline: { backgroundColor: 'transparent', borderWidth: 2, borderColor: '#ffffff' },
  againText: { fontSize: 20, fontWeight: '700', color: '#ffffff', textAlign: 'center' },
});
