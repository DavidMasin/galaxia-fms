// The driver's practice: who drives, what is driven, one button to start, and again. No schedule and no committing.
//
// What the field says about the robots changes its length all the time, so it stands under the buttons, never above.

import { useKeepAwake } from 'expo-keep-awake';
import { router } from 'expo-router';
import { useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import type { PracticeRun, PracticeState } from '@/api/types';
import { StationLine } from '@/components/match';
import { clockText, matchState } from '@/lib/clock';
import { average, cyclesOf, isRecord, isUnderWay, pointsOf } from '@/lib/practice-runs';
import { leftToRight } from '@/lib/scoring';
import { sentence } from '@/lib/words';
import { useAsk } from '@/store/dialog';
import { useClient, useLive, useMay, useOnline } from '@/store/session';
import { usePracticeClock } from '@/store/use-practice-clock';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';
import { radius, space, useColors } from '@/theme';
import { haptics } from './haptics';
import { Button, Choices, Empty, Field, Figure, HoldButton, List, Notice, Panel, Pill, Row, Screen, Section, Txt, useAction } from './ui';

const somebodyElse = '+';
const minutes = ['2', '5', '10', '15'];

export function Drive() {
  const practice = useLive('practice');
  const { everOnline } = useOnline();
  if (practice === undefined) {
    return <Screen id="drive"><Empty text={everOnline ? t.drive.older : ''} loading={!everOnline} testID="drive.older" /></Screen>;
  }
  return <Practice practice={practice} />;
}

function Practice({ practice }: { practice: PracticeState }) {
  const client = useClient();
  const { online } = useOnline();
  const mayRun = useMay('run_matches');
  const mayScore = useMay('score');
  const game = useLive('game');
  const time = useLive('matchTime');
  const ask = useAsk();
  const { run, busy, error } = useAction();
  const left = usePracticeClock(practice);
  const underWay = isUnderWay(practice);
  const act = (what: string, body: unknown = {}) => run(what, () => client.post(`/api/v1/practice/${what}`, body));
  const setUp = (change: Partial<Pick<PracticeState, 'teams' | 'part' | 'driver' | 'freeMinutes'>>) => act('setup', change);
  const part = practice.parts.find(({ id }) => id === practice.part);
  const stations = (game?.stations ?? []).filter((station) => (practice.teams?.[station] ?? 0) > 0);
  const stationsWithTeams = Object.values(practice.teams ?? {}).filter((team) => team > 0).length;
  const waiting = practice.waitingFor ?? [];
  const held = practice.robotsHeld;
  const over = practice.state === 'over';
  const waits = waiting.length > 0;

  return (
    // The clock comes back into view when a run starts, wherever the screen was.
    <Screen id="drive" top={underWay ? 'run' : 'before'}>
      {underWay && <StayAwake />}
      <Clock practice={practice} left={left} partName={part?.name ?? ''} />
      {practice.state === 'busy' && (
        <Notice tone="warn" title={t.drive.busy} text={practice.onField ?? ''} testID="drive.busy">
          <Button small title={t.practice.toMatch} testID="drive.toMatch" onPress={() => router.push('/match/control')} style={{ alignSelf: 'flex-start' }} />
        </Notice>
      )}
      {practice.state === 'running' && (mayRun || mayScore) && (
        <Marks marks={practice.marks ?? []} disabled={!online} onMark={() => act('mark')} onUndo={() => (
          run('undo', () => client.request('/api/v1/practice/mark', { method: 'DELETE' }))
        )} />
      )}
      {practice.state === 'over' && practice.lastRun && <LastRun run={practice.lastRun} />}
      {mayRun && (practice.state === 'ready' || practice.state === 'waiting' || over) && (
        <HoldButton
          title={held ? (over ? t.drive.again : t.drive.start) : over ? t.drive.clockAgain : t.drive.startClock}
          holdTitle={held ? t.match.startHold : t.drive.startClockHold}
          disabled={!online || waits || practice.state === 'waiting'} busy={busy === 'start'} testID="drive.start" onDone={() => act('start')}
        />
      )}
      {mayRun && underWay && ( // Stopping never asks.
        <Button title={held ? t.drive.end : t.drive.endClock} busy={busy === 'stop'} disabled={!online} testID="drive.end" onPress={() => act('stop')} />
      )}
      {mayRun && stationsWithTeams > 0 && (practice.state === 'idle' || (practice.state === 'busy' && matchState(time) === 'pre')) && (
        <Button
          title={t.drive.prepare} kind="primary" busy={busy === 'next'} disabled={!online} testID="drive.prepare"
          onPress={() => (practice.state === 'idle' ? act('next') : ask({
            title: t.drive.prepareAsk(practice.onField ?? ''), text: t.drive.prepareText, confirm: t.drive.prepare,
            onConfirm: () => act('next'),
          }))}
        />
      )}
      {error !== null && <Notice text={error} testID="drive.error" />}
      {!mayRun && <Notice tone="muted" text={t.drive.viewOnly} />}
      {!held && <Notice tone="warn" text={t.drive.notHeld} testID="drive.notHeld" />}
      {waits && (practice.state === 'waiting' || over) && (
        <Notice tone="warn" title={t.home.notReady} text={waiting.map(sentence).join('\n')} testID="drive.waiting" />
      )}

      {mayRun && practice.state === 'idle' && stationsWithTeams === 0 && (
        <Button title={t.drive.noRobots} kind="primary" testID="drive.chooseRobots" onPress={() => router.push('/match/robots')} />
      )}
      {!underWay && mayRun && practice.state !== 'busy' && (
        <SetUp practice={practice} disabled={!online || busy !== null} setUp={setUp} />
      )}

      {stations.length > 0 && (
        <Section title={t.drive.robots}>
          <List>{stations.map((station) => <StationLine key={station} id={station} />)}</List>
        </Section>
      )}
      <List>
        {mayRun && !underWay && (
          <Row
            title={t.titles.match.robots} icon="robot" testID="drive.robots" detail={stations.length === 0 ? t.drive.noRobots : undefined}
            onPress={() => router.push('/match/robots')}
          />
        )}
        <Row title={t.titles.match.runs} icon="chart" testID="drive.runs" onPress={() => router.push('/match/runs')} />
        <Row
          title={t.titles.match.control} detail={t.drive.controlDetail} icon="match" testID="drive.control"
          onPress={() => router.push('/match/control')}
        />
      </List>
    </Screen>
  );
}

function StayAwake() {
  useKeepAwake();
  return null;
}

function Clock({ practice, left, partName }: { practice: PracticeState; left: number; partName: string }) {
  const game = useLive('game');
  const { online } = useOnline();
  const running = practice.state === 'running';
  const frozen = !online && isUnderWay(practice);
  const points = game === undefined ? [] : leftToRight(game).map(({ id }) => practice.score?.[id] ?? 0);
  return (
    <Panel style={{ alignItems: 'center', gap: space.xs }} testID="drive.clock">
      <Txt variant="heading" style={{ textAlign: 'center' }}>{[practice.driver || t.drive.nobody, partName].filter(Boolean).join(', ')}</Txt>
      <Figure size={88} testID="drive.time" label={t.match.timeLabel(Math.floor(left / 60), left % 60)}>{clockText(left)}</Figure>
      <Txt variant="small" tone={frozen ? 'bad' : running && practice.robotsHeld ? 'good' : 'muted'} style={{ fontWeight: '600' }} testID="drive.state">
        {frozen ? t.drive.frozen : running && practice.phase ? practice.phase : t.drive.states[practice.state]}
      </Txt>
      {points.some((score) => score > 0) && <Txt variant="small" testID="drive.score">{t.drive.score(points.join(' : '))}</Txt>}
    </Panel>
  );
}

// One big button for whoever watches the robot, to be pressed without looking.
function Marks({ marks, disabled, onMark, onUndo }: { marks: number[]; disabled: boolean; onMark: () => void; onUndo: () => void }) {
  const colors = useColors();
  const cycles = cyclesOf(marks);
  const last = cycles.at(-1);
  return (
    <View style={{ gap: space.s }}>
      <Pressable
        testID="drive.mark" accessibilityRole="button" accessibilityLabel={`${t.drive.mark}, ${marks.length}`} disabled={disabled}
        onPress={() => { // Not as the finger comes down: that is also how a scroll begins.
          haptics.press();
          onMark();
        }}
        style={({ pressed }) => [
          styles.mark, { backgroundColor: colors.panel, borderColor: disabled ? colors.line : colors.brandFill },
          pressed && { backgroundColor: colors.brandSoft },
        ]}
      >
        <Figure size={44}>{marks.length}</Figure>
        <Txt variant="heading" style={{ textAlign: 'center' }}>{t.drive.mark}</Txt>
        <Txt variant="small" tone="muted" style={{ textAlign: 'center' }} testID="drive.cycles">
          {last === undefined ? t.drive.markHint : t.drive.cycles(last.toFixed(1), average(cycles)!.toFixed(1))}
        </Txt>
      </Pressable>
      <Button small title={t.drive.unmark} icon="undo" disabled={disabled || marks.length === 0} testID="drive.unmark" onPress={onUndo} />
    </View>
  );
}

function LastRun({ run }: { run: PracticeRun }) {
  const game = useLive('game');
  const runs = useRequest<{ runs: PracticeRun[] | null }>((c) => c.get('/api/v1/practice/runs?limit=200'), `runs-${run.id}`);
  const points = pointsOf(game, run);
  const cycle = average(cyclesOf(run.marks));
  // Nothing here can be pressed: the finger that marked the last cycle may still come down.
  return (
    <Panel testID="drive.last">
      <View style={{ flexDirection: 'row', alignItems: 'center', gap: space.m }}>
        <Txt variant="heading" style={{ flex: 1 }}>{run.stopped ? t.drive.stopped : t.drive.done}</Txt>
        {isRecord(game, runs.data?.runs ?? [], run) && <Pill text={t.drive.record} tone="good" testID="drive.record" />}
      </View>
      <Txt>
        {[
          points > 0 ? t.drive.points(points) : '', cycle === null ? '' : t.drive.averageCycle(cycle.toFixed(1)),
          run.minBattery > 0 ? t.drive.battery(run.minBattery.toFixed(1)) : '',
          run.linkLostSec > 0 ? t.drive.lost(run.linkLostSec.toFixed(1)) : '',
        ].filter(Boolean).join('\n') || t.logs.nothing}
      </Txt>
    </Panel>
  );
}

function SetUp({ practice, disabled, setUp }: {
  practice: PracticeState; disabled: boolean;
  setUp: (change: Partial<Pick<PracticeState, 'driver' | 'part' | 'freeMinutes'>>) => Promise<boolean>;
}) {
  const [typing, setTyping] = useState(false);
  const [name, setName] = useState('');
  const drivers = [...new Set([practice.driver, ...(practice.drivers ?? [])].filter(Boolean))].slice(0, 8);
  const asking = typing || drivers.length === 0;
  const save = async () => {
    if (name.trim() !== '' && await setUp({ driver: name.trim() })) {
      setName('');
      setTyping(false);
    }
  };
  return (
    <>
      <Section title={t.drive.driver}>
        {drivers.length > 0 && (
          <Choices
            label={t.drive.driver} testID="drive.driver" selected={asking ? somebodyElse : practice.driver} disabled={disabled}
            choices={[...drivers.map((driver) => ({ id: driver, name: driver })), { id: somebodyElse, name: t.drive.somebodyElse }]}
            onSelect={(id) => {
              setTyping(id === somebodyElse);
              if (id !== somebodyElse && id !== practice.driver) {
                setUp({ driver: id });
              }
            }}
          />
        )}
        {asking && (
          <>
            <Field label={t.drive.driverName} value={name} onChangeText={setName} maxLength={30} onSubmitEditing={save} testID="drive.driverName" />
            <Button title={t.save} disabled={disabled || name.trim() === ''} onPress={save} testID="drive.driverSave" />
          </>
        )}
      </Section>
      <Section title={t.drive.part}>
        <Choices
          label={t.drive.part} testID="drive.part" selected={practice.part} disabled={disabled}
          choices={practice.parts.map(({ id, name: partName }) => ({ id, name: partName }))} onSelect={(id) => setUp({ part: id })}
        />
        {practice.part === 'free' && (
          <Choices
            label={t.drive.minutes} testID="drive.minutes" selected={String(practice.freeMinutes)} disabled={disabled}
            choices={minutes.filter((id) => Number(id) <= (practice.maxFreeMinutes ?? Infinity)).map((id) => ({ id, name: t.timeout.minutes(id) }))}
            onSelect={(id) => setUp({ freeMinutes: Number(id) })}
          />
        )}
      </Section>
    </>
  );
}

const styles = StyleSheet.create({
  mark: {
    minHeight: 160, borderRadius: radius.l, borderWidth: 2, alignItems: 'center', justifyContent: 'center',
    padding: space.l, gap: space.xs,
  },
});
