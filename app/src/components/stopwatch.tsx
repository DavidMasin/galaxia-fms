// The coach's stopwatch, which needs no field and tells none: what is timed, one press to start, and again.

import { useKeepAwake } from 'expo-keep-awake';
import { useEffect, useRef, useState } from 'react';
import type { PracticeRun } from '@/api/types';
import { clockText } from '@/lib/clock';
import {
  amounts, begin, type Current, driversOf, end, type Exercise, exerciseOf, type Kind, lapsOf, limitOf, nameOf, press, secondsOf, settle, timeName, unpress,
} from '@/lib/practice-phone';
import { standingOf } from '@/lib/practice-results';
import { average, cyclesOf } from '@/lib/practice-runs';
import { changePhonePractice, phonePractice, useKept, usePhonePractice } from '@/store/phone-practice';
import { t as words } from '@/strings';
import { t } from '@/strings/app-practice';
import { cue, prepareCues } from './cues';
import { BigClock, Pair, PressButton } from './practice-clock';
import { QuickNote, ResultPanel } from './practice-result';
import { SoundsRow, StopwatchRow } from './practice-rows';
import { saveNote } from './phone-runs';
import { Button, Choices, Field, List, Notice, Screen, Section, Txt } from './ui';

// How long nothing starts after a run: the finger that pressed for the last lap may come down once more.
const restMs = 1200;

export function Stopwatch() {
  const practice = usePhonePractice();
  const kept = useKept();
  const { current, exercise, runs } = practice;
  const [ranId, setRanId] = useState<number | null>(null);
  const [resting, setResting] = useState(false);
  const wasOn = useRef(current?.goAt ?? null);
  useEffect(prepareCues, []);
  const on = current?.goAt ?? null;
  useEffect(() => {
    const before = wasOn.current;
    wasOn.current = on;
    // Broken off before its start, it left no run.
    if (before === null || on !== null || phonePractice().runs[0]?.id !== before) {
      return undefined;
    }
    cue('end');
    setRanId(before);
    setResting(true);
    const timer = setTimeout(() => setResting(false), restMs);
    return () => clearTimeout(timer);
  }, [on]);
  const last = runs.find((run) => run.id === ranId);
  return (
    <Screen id="stopwatch" top={current === null ? 'before' : 'run'}>
      {current !== null ? <Running key={current.goAt} current={current} /> : (
        <>
          <Before exercise={exercise} driver={practice.driver} seconds={last?.seconds} />
          {last && (
            <ResultPanel
              testID="stopwatch.last" title={last.partName} run={last} standing={standingOf(undefined, runs, last)}
              lines={linesOf(last)}
            />
          )}
          <Button
            title={last ? t.again : t.start} kind="primary" disabled={resting} testID="stopwatch.start"
            onPress={() => changePhonePractice((now) => begin(now, Date.now()))}
          />
          {last && <QuickNote key={last.id} note={last.note ?? ''} onSave={(note) => saveNote(last.id, note)} testID="stopwatch.note" />}
        </>
      )}
      {!kept && <Notice text={t.notKept} testID="stopwatch.notKept" />}
      {current === null && <SetUp exercise={exercise} driver={practice.driver} known={driversOf(runs)} />}
      <Section note={t.onlyHere}><List>{current === null && <SoundsRow />}<StopwatchRow runs /></List></Section>
    </Screen>
  );
}

export function linesOf(run: PracticeRun): string[] {
  const marks = run.marks?.length ?? 0;
  const race = run.part.startsWith('race:');
  const time = average(race ? lapsOf(run) : cyclesOf(run.marks));
  return [
    run.stopped ? t.early : '', marks > 0 && (run.stopped || run.part === 'clock') ? t.pressed(t.times(marks)) : '',
    time === null ? '' : race ? t.averageLap(time.toFixed(1)) : words.drive.averageCycle(time.toFixed(1)),
  ];
}

const OnlyClock = () => <Txt variant="small" tone="warn" style={{ textAlign: 'center' }} testID="stopwatch.onlyClock">{t.onlyClock}</Txt>;

const heading = (driver: string, exercise: Exercise) => [driver.trim(), nameOf(exercise)].filter(Boolean).join(', ');

function Before({ exercise, driver, seconds }: { exercise: Exercise; driver: string; seconds?: number }) {
  const text = seconds === undefined ? clockText(exercise.kind === 'count' ? exercise.amount : 0)
    : `${clockText(Math.floor(seconds))}.${Math.floor((seconds % 1) * 10)}`;
  return (
    <BigClock
      text={text} heading={heading(driver, exercise)} state={seconds === undefined ? t.ready : t.over} timeID="stopwatch.time" stateID="stopwatch.state"
    >
      <OnlyClock />
    </BigClock>
  );
}

function Running({ current }: { current: Current }) {
  useKeepAwake();
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const timer = setInterval(() => {
      setNow(Date.now());
      changePhonePractice((practice) => settle(practice, Date.now()));
    }, 50);
    return () => clearInterval(timer);
  }, []);
  const { exercise, marks } = current;
  const { kind, amount } = exercise;
  const seconds = secondsOf(current, now);
  const started = seconds >= 0;
  const toStart = started ? 0 : Math.ceil(-seconds);
  const left = Math.max(0, Math.ceil(limitOf(exercise) - seconds));
  const tick = !started ? toStart : kind === 'count' && left <= 3 ? left : 0;
  useEffect(() => {
    if (tick > 0) {
      cue('tick');
    }
  }, [tick]);
  const wasStarted = useRef(started);
  useEffect(() => {
    if (started && !wasStarted.current) {
      cue('go');
    }
    wasStarted.current = started;
  }, [started]);
  const lap = marks.length === 0 ? null : marks[marks.length - 1] - (marks[marks.length - 2] ?? 0);
  const cycles = cyclesOf(marks);
  const hint = lap === null ? t.pressHint[kind] : kind === 'race' ? `${t.lastLap(lap.toFixed(1))}, ${t.lapsLeft(amount - marks.length)}`
    : cycles.length === 0 ? t.pressHint[kind] : words.drive.cycles(lap.toFixed(1), average(cycles)!.toFixed(1));
  return (
    <>
      <BigClock
        text={!started ? String(toStart) : clockText(kind === 'count' ? left : Math.floor(seconds))} heading={heading(current.driver, exercise)}
        state={started ? t.running : t.startsIn} timeID="stopwatch.time" stateID="stopwatch.state"
      >
        <OnlyClock />
      </BigClock>
      <PressButton
        count={marks.length} title={t.press[kind]} hint={hint} disabled={!started} testID="stopwatch.press" hintID="stopwatch.hint"
        onPress={() => {
          const at = Date.now(); // Before anything else, so that the time is that of the press.
          changePhonePractice((practice) => press(practice, at));
        }}
      />
      <Pair>
        <Button
          title={t.undo} label={t.undoLabel} icon="undo" disabled={marks.length === 0} style={{ flex: 1 }} testID="stopwatch.undo"
          onPress={() => changePhonePractice(unpress)}
        />
        <Button
          title={started ? t.stopClock : t.cancel} style={{ flex: 1 }} testID="stopwatch.end"
          onPress={() => changePhonePractice((practice) => end(practice, Date.now()))}
        />
      </Pair>
    </>
  );
}

function SetUp({ exercise, driver, known }: { exercise: Exercise; driver: string; known: string[] }) {
  const choose = (next: Exercise) => changePhonePractice((practice) => ({ ...practice, exercise: next }));
  const setDriver = (name: string) => changePhonePractice((practice) => ({ ...practice, driver: name }));
  const { kind } = exercise;
  return (
    <>
      <Section title={t.kind} note={t.kindNotes[kind]}>
        <Choices<Kind>
          label={t.kind} testID="stopwatch.kind" selected={kind} onSelect={(next) => choose(exerciseOf(next))}
          choices={(Object.keys(t.kinds) as Kind[]).map((id) => ({ id, name: t.kinds[id] }))}
        />
        {amounts[kind].length > 0 && (
          <Choices
            label={kind === 'count' ? t.time : t.laps} testID="stopwatch.amount" selected={String(exercise.amount)}
            choices={amounts[kind].map((amount) => ({ id: String(amount), name: kind === 'count' ? timeName(amount) : t.lapsOf(amount) }))}
            onSelect={(amount) => choose(exerciseOf(kind, Number(amount)))}
          />
        )}
      </Section>
      <Section title={t.driver}>
        {known.length > 0 && (
          <Choices
            label={t.driver} testID="stopwatch.known" selected={driver.trim()} onSelect={setDriver}
            choices={known.slice(0, 8).map((name) => ({ id: name, name }))}
          />
        )}
        <Field label={words.drive.driverName} value={driver} onChangeText={setDriver} maxLength={30} hint={t.driverHint} autoCorrect={false} testID="stopwatch.driver" />
      </Section>
    </>
  );
}
