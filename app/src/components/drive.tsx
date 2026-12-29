// The driver's practice: who drives, what is driven, one button to start, and again. No schedule and no committing.
//
// What the field says about the robots changes its length all the time, so it stands under the buttons, never above.
// Whoever coaches presses without looking, so a button never takes the place of another one that is pressed often.

import { useKeepAwake } from 'expo-keep-awake';
import { type Href, router } from 'expo-router';
import { type ReactNode, useEffect, useState } from 'react';
import { View } from 'react-native';
import type { PracticeRun, PracticeState } from '@/api/types';
import type { PracticeRunWithDrill, PracticeStateWithDrills } from '@/api/types-app-practice';
import { StationLine } from '@/components/match';
import { clockText, exactText, matchState } from '@/lib/clock';
import { standingOf } from '@/lib/practice-results';
import { average, countsUp, cyclesIn, cyclesOf, drillOf, hasTargets, isUnderWay, phaseOf } from '@/lib/practice-runs';
import { leftToRight } from '@/lib/scoring';
import { sentence } from '@/lib/words';
import { useAsk } from '@/store/dialog';
import { useFieldUse } from '@/store/field-use';
import { useClient, useLive, useMay, useOnline } from '@/store/session';
import { usePracticeClock } from '@/store/use-practice-clock';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';
import { t as p } from '@/strings/app-practice';
import { space, useColors } from '@/theme';
import { BigClock, Pair, PressButton } from './practice-clock';
import { QuickNote, ResultPanel } from './practice-result';
import { SoundsRow, StopwatchRow } from './practice-rows';
import { Button, Choices, Empty, Field, Figure, HoldButton, List, Notice, Row, Screen, Section, Txt, useAction } from './ui';

const somebodyElse = '+';
const minutes = ['2', '5', '10', '15'];

export function Drive() {
  const practice = useLive('practice');
  const { everOnline } = useOnline();
  const use = useFieldUse();
  if (practice === undefined) {
    // A field that has said what it is used for has practice too, and its word is on the way.
    const older = everOnline && use === '';
    return (
      <Screen id="drive">
        <Empty text={older ? t.drive.older : ''} loading={!older} testID="drive.older" />
        <Section note={p.offline}><List><StopwatchRow /></List></Section>
      </Screen>
    );
  }
  return <Practice practice={practice as PracticeStateWithDrills} />;
}

function Practice({ practice }: { practice: PracticeStateWithDrills }) {
  const client = useClient();
  const { online } = useOnline();
  const mayRun = useMay('run_matches');
  const mayScore = useMay('score');
  const game = useLive('game');
  const time = useLive('matchTime');
  const ask = useAsk();
  const { run, busy, error } = useAction();
  const { shown, toStart } = usePracticeClock(practice);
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
  // The field makes the next run ready by itself after a while. What came of the last one stays until that starts, so that
  // nothing moves under the finger and a note can be finished.
  const [ran, setRan] = useState(false);
  useEffect(() => {
    if (underWay) {
      setRan(true);
    }
  }, [underWay]);
  const endButton = mayRun && ( // Stopping never asks.
    <Button
      title={held ? t.drive.end : t.drive.endClock} busy={busy === 'stop'} disabled={!online} testID="drive.end" style={practice.state === 'running' && !held && { flex: 1 }}
      onPress={() => act('stop')}
    />
  );
  const ended = !underWay && (over || ran) ? practice.lastRun : null;

  return (
    // The clock comes back into view when a run starts, wherever the screen was.
    <Screen id="drive" top={underWay ? 'run' : 'before'}>
      {underWay && <StayAwake />}
      <Clock practice={practice} seconds={shown} toStart={toStart} partName={part?.name ?? ''} ended={ended} />
      {practice.state === 'busy' && (
        <Notice tone="warn" title={t.drive.busy} text={practice.onField ?? ''} testID="drive.busy">
          <Button small title={t.practice.toMatch} testID="drive.toMatch" onPress={() => router.push('/match/control')} style={{ alignSelf: 'flex-start' }} />
        </Notice>
      )}
      {practice.state === 'running' && (mayRun || mayScore) && (
        <Marks practice={practice} disabled={!online} onMark={() => act('mark')} end={endButton} onUndo={() => (
          run('undo', () => client.request('/api/v1/practice/mark', { method: 'DELETE' }))
        )} />
      )}
      {ended && <LastRun run={ended} />}
      {mayRun && (practice.state === 'ready' || practice.state === 'waiting' || over) && (
        <HoldButton
          title={held ? (ended ? t.drive.again : t.drive.start) : ended ? t.drive.clockAgain : t.drive.startClock}
          holdTitle={held ? t.match.startHold : t.drive.startClockHold}
          disabled={!online || waits || practice.state === 'waiting'} busy={busy === 'start'} testID="drive.start" onDone={() => act('start')}
        />
      )}
      {practice.state === 'countdown' && endButton}
      {mayRun && stationsWithTeams > 0 && (practice.state === 'idle' || (practice.state === 'busy' && matchState(time) === 'pre')) && (
        <Button
          title={t.drive.prepare} kind="primary" busy={busy === 'next'} disabled={!online} testID="drive.prepare"
          onPress={() => (practice.state === 'idle' ? act('next') : ask({
            title: t.drive.prepareAsk(practice.onField ?? ''), text: t.drive.prepareText, confirm: t.drive.prepare,
            onConfirm: () => act('next'),
          }))}
        />
      )}
      {ended && mayRun && (
        <QuickNote
          key={ended.id} note={ended.note ?? ''} disabled={!online} busy={busy === 'note'} testID="drive.note"
          onSave={(note) => run('note', () => client.request(`/api/v1/practice/runs/${ended.id}`, { method: 'PATCH', body: { note } }))}
        />
      )}
      {error !== null && <Notice text={error} testID="drive.error" />}
      {!online && (
        <Notice tone="warn" title={p.offlineTitle} text={p.offline} testID="drive.offline">
          <Button small title={p.open} testID="drive.stopwatch" onPress={() => router.push('/stopwatch' as Href)} style={{ alignSelf: 'flex-start' }} />
        </Notice>
      )}
      {!mayRun && <Notice tone="muted" text={t.drive.viewOnly} />}
      {waits && (practice.state === 'waiting' || over) && (
        <Notice tone="warn" title={t.home.notReady} text={waiting.map(sentence).join('\n')} testID="drive.waiting" />
      )}

      {mayRun && practice.state === 'idle' && stationsWithTeams === 0 && (
        <Button title={t.drive.noRobots} kind="primary" testID="drive.chooseRobots" onPress={() => router.push('/match/robots')} />
      )}
      {!underWay && mayRun && practice.state !== 'busy' && (
        <SetUp practice={practice} disabled={!online || busy !== null} setUp={setUp} />
      )}

      {!held && <Notice tone="warn" text={t.drive.notHeld} testID="drive.notHeld" />}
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
        <SoundsRow />
        <StopwatchRow />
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

function resultValue(run: PracticeRunWithDrill): number | undefined {
  return run.drill?.kind === 'fastest' && run.result?.unit === 'seconds' ? run.result.value : undefined; // Another kind's is an average.
}

function Clock({ practice, seconds, toStart, partName, ended }: {
  practice: PracticeStateWithDrills; seconds: number; toStart: number; partName: string; ended: PracticeRun | null | undefined;
}) {
  const colors = useColors();
  const game = useLive('game');
  const { online } = useOnline();
  const running = practice.state === 'running';
  const frozen = !online && isUnderWay(practice);
  const points = game === undefined ? [] : leftToRight(game).map(({ id }) => practice.score?.[id] ?? 0);
  const target = practice.drill?.target;
  // What a drill against the clock took stays on it, as the result says it.
  const took = ended && ended.part === practice.part && countsUp(practice) ? (resultValue(ended) ?? ended.seconds) : null;
  const phase = phaseOf(practice);
  return (
    <BigClock
      heading={[practice.driver || t.drive.nobody, partName].filter(Boolean).join(', ')} testID="drive.clock" timeID="drive.time" stateID="drive.state"
      text={toStart > 0 ? String(toStart) : took !== null ? exactText(took) : clockText(seconds)}
      label={took !== null ? p.secondsLong(took.toFixed(1)) : t.match.timeLabel(Math.floor(seconds / 60), seconds % 60)}
      state={frozen ? t.drive.frozen : phase !== '' ? phase : t.drive.states[practice.state]}
      tone={frozen ? 'bad' : running && practice.robotsHeld ? 'good' : 'muted'} color={frozen ? colors.faint : undefined}
    >
      {running && hasTargets(practice) && ( // Its place stays between two targets, or the button under it would move.
        <View style={{ alignItems: 'center' }} accessibilityLiveRegion="assertive">
          <Txt variant="small" tone="muted">{target ? p.drive : p.nextTarget}</Txt>
          <Figure size={40} color={colors.brandText} testID="drive.target">{target?.name ?? '…'}</Figure>
        </View>
      )}
      {!practice.robotsHeld && practice.state !== 'busy' && (
        <Txt variant="small" tone="warn" style={{ textAlign: 'center' }} testID="drive.driverStops">{p.driverStops}</Txt>
      )}
      {points.some((score) => score > 0) && <Txt variant="small" testID="drive.score">{t.drive.score(points.join(' : '))}</Txt>}
    </BigClock>
  );
}

function Marks({ practice, disabled, onMark, onUndo, end }: {
  practice: PracticeStateWithDrills; disabled: boolean; onMark: () => void; onUndo: () => void; end: ReactNode;
}) {
  const marks = practice.marks ?? [];
  const drill = drillOf(practice);
  const now = practice.drill;
  const targets = hasTargets(practice);
  const cycles = cyclesOf(marks);
  const last = cycles.at(-1);
  const hint = drill
    ? (drill.counts === 'sensor' ? p.sensorCounts : (now?.count ?? 0) === 0 ? sentence(drill.words ?? '')
      : p.counted(now!.count, now!.last ? now!.last.toFixed(1) : ''))
    : last === undefined ? t.drive.markHint : t.drive.cycles(last.toFixed(1), average(cycles)!.toFixed(1));
  const undo = !targets && (
    <Button
      title={p.undo} label={p.undoLabel} icon="undo" disabled={disabled || marks.length === 0} testID="drive.unmark" onPress={onUndo}
      style={!practice.robotsHeld && { flex: 1 }}
    />
  );
  return (
    <View style={{ gap: space.s }}>
      <PressButton
        count={now?.count ?? marks.length} title={targets ? p.reached : drill ? p.countOne : t.drive.mark} hint={hint}
        disabled={disabled || (targets && !now?.target)} onPress={onMark} low={targets} testID="drive.mark" hintID="drive.cycles"
      />
      {practice.robotsHeld // Then the end is what disables the robots, and no thumb may find Undo in its place.
        ? <>{end}{undo}</> : <Pair>{undo}{end}</Pair>}
      {now?.problem ? <Notice tone="warn" text={sentence(now.problem)} testID="drive.problem" /> : null}
    </View>
  );
}

function LastRun({ run }: { run: PracticeRun }) {
  const game = useLive('game');
  const runs = useRequest<{ runs: PracticeRun[] | null }>((c) => c.get('/api/v1/practice/runs?limit=500'), `runs-${run.id}`);
  const cycle = average(cyclesIn(run));
  return (
    <ResultPanel
      testID="drive.last" title={run.stopped ? t.drive.stopped : t.drive.done} run={run} standing={standingOf(game, runs.data?.runs ?? [], run)}
      lines={[
        cycle === null ? '' : t.drive.averageCycle(cycle.toFixed(1)), run.minBattery > 0 ? t.drive.battery(run.minBattery.toFixed(1)) : '',
        run.linkLostSec > 0 ? t.drive.lost(run.linkLostSec.toFixed(1)) : '',
      ]}
    />
  );
}

function SetUp({ practice, disabled, setUp }: {
  practice: PracticeStateWithDrills; disabled: boolean;
  setUp: (change: Partial<Pick<PracticeState, 'driver' | 'part' | 'freeMinutes'>>) => Promise<boolean>;
}) {
  const [typing, setTyping] = useState(false);
  const [name, setName] = useState('');
  const drivers = [...new Set([practice.driver, ...(practice.drivers ?? [])].filter(Boolean))].slice(0, 8);
  const asking = typing || drivers.length === 0;
  const drills = practice.parts.filter(({ drill }) => drill);
  const chosen = drills.find(({ id }) => id === practice.part)?.drill;
  const choose = (id: string) => setUp({ part: id });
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
      {drills.length > 0 && (
        <Section title={p.drills} note={chosen?.words ? sentence(chosen.words) : undefined}>
          <Choices
            label={p.drills} testID="drive.drill" selected={practice.part} disabled={disabled} choices={drills.map(({ id, name: of }) => ({ id, name: of }))}
            onSelect={choose}
          />
        </Section>
      )}
      <Section title={drills.length > 0 ? p.parts : t.drive.part}>
        <Choices
          label={t.drive.part} testID="drive.part" selected={practice.part} disabled={disabled}
          choices={practice.parts.filter(({ drill }) => !drill).map(({ id, name: partName }) => ({ id, name: partName }))} onSelect={choose}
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
