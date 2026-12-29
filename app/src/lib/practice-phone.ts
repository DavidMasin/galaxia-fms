// The stopwatch that needs no field: what it can measure, its clock, and the runs that are kept on the phone.

import type { PracticeRun } from '@/api/types';
import { t } from '@/strings/app-practice';

export type Kind = 'count' | 'race' | 'clock';

// amount is the seconds of a count, the laps of a race, and nothing for the clock.
export interface Exercise { kind: Kind; amount: number }

export const amounts: Record<Kind, number[]> = { count: [30, 60, 120, 180, 300, 600], race: [1, 3, 5, 10, 20], clock: [] };
const usual: Record<Kind, number> = { count: 120, race: 3, clock: 0 };

export const exerciseOf = (kind: Kind, amount = usual[kind]): Exercise => ({ kind, amount: kind === 'clock' ? 0 : amount });
export const partOf = ({ kind, amount }: Exercise) => (kind === 'clock' ? kind : `${kind}:${amount}`);

export function nameOf({ kind, amount }: Exercise): string {
  return kind === 'clock' ? t.kinds.clock : kind === 'count' ? t.countName(timeName(amount)) : t.raceName(amount);
}

export function timeName(seconds: number): string {
  return seconds < 60 ? t.seconds(seconds) : t.minutes(seconds / 60);
}

export interface Current {
  exercise: Exercise;
  driver: string;
  goAt: number; // When the clock starts, after the count-in.
  marks: number[];
}

export interface PhonePractice {
  version: 1;
  exercise: Exercise;
  driver: string;
  sounds: boolean;
  runs: PracticeRun[]; // The newest first.
  current: Current | null;
}

export const empty: PhonePractice = {
  version: 1, exercise: exerciseOf('count'), driver: '', sounds: true, runs: [], current: null,
};

export const countInMs = 3000;
export const longestSec = 3600; // A clock that was forgotten.
const mostRuns = 2000;
const mostMarks = 500;
const hundredths = (seconds: number) => Math.round(seconds * 100) / 100;

export const secondsOf = (current: Current, now: number) => (now - current.goAt) / 1000;

// When the clock ends by itself. A race ends with its last lap.
export const limitOf = ({ kind, amount }: Exercise) => (kind === 'count' ? amount : longestSec);

export function begin(practice: PhonePractice, now: number): PhonePractice {
  return practice.current !== null ? practice : {
    ...practice, current: { exercise: practice.exercise, driver: practice.driver.trim(), goAt: now + countInMs, marks: [] },
  };
}

function finish(practice: PhonePractice, current: Current, seconds: number, stopped: boolean): PhonePractice {
  const planned = current.exercise.kind === 'count' ? current.exercise.amount : 0;
  const run: PracticeRun = {
    // Two runs never have the same start, so its time names a run.
    id: current.goAt, startedAt: new Date(current.goAt).toISOString(), driver: current.driver, teams: {},
    part: partOf(current.exercise), partName: nameOf(current.exercise), seconds: hundredths(seconds), plannedSeconds: planned,
    stopped, score: null, minBattery: 0, linkLostSec: 0, marks: current.marks,
  };
  return { ...practice, current: null, runs: [run, ...practice.runs].slice(0, mostRuns) };
}

// Ends what has ended by now, also when the app was away meanwhile.
export function settle(practice: PhonePractice, now: number): PhonePractice {
  const { current } = practice;
  if (current === null) {
    return practice;
  }
  const limit = limitOf(current.exercise);
  return secondsOf(current, now) >= limit ? finish(practice, current, limit, current.exercise.kind === 'race') : practice;
}

export function press(practice: PhonePractice, now: number): PhonePractice {
  const settled = settle(practice, now);
  const { current } = settled;
  if (current === null || secondsOf(current, now) <= 0 || current.marks.length >= mostMarks) {
    return settled;
  }
  const marked = { ...current, marks: [...current.marks, hundredths(secondsOf(current, now))] };
  return marked.exercise.kind === 'race' && marked.marks.length >= marked.exercise.amount
    ? finish(settled, marked, secondsOf(marked, now), false) : { ...settled, current: marked };
}

export function unpress(practice: PhonePractice): PhonePractice {
  const { current } = practice;
  return current === null ? practice : { ...practice, current: { ...current, marks: current.marks.slice(0, -1) } };
}

// Ending it before the count-in is over leaves no run. The clock alone has no end of its own, so ending it is no breaking off.
export function end(practice: PhonePractice, now: number): PhonePractice {
  const settled = settle(practice, now);
  const { current } = settled;
  if (current === null) {
    return settled;
  }
  const seconds = secondsOf(current, now);
  return seconds <= 0 ? { ...settled, current: null } : finish(settled, current, seconds, current.exercise.kind !== 'clock');
}

export function changeRun(practice: PhonePractice, id: number, change: Partial<Pick<PracticeRun, 'driver' | 'note'>>): PhonePractice {
  return { ...practice, runs: practice.runs.map((run) => (run.id === id ? { ...run, ...change } : run)) };
}

export const removeRun = (practice: PhonePractice, id: number): PhonePractice => (
  { ...practice, runs: practice.runs.filter((run) => run.id !== id) });

export const driversOf = (runs: PracticeRun[]) => [...new Set(runs.map((run) => run.driver).filter(Boolean))];

// Laps are counted from the start, as the start is where a lap begins.
export function lapsOf(run: Pick<PracticeRun, 'marks'>): number[] {
  return (run.marks ?? []).map((mark, index, marks) => mark - (index === 0 ? 0 : marks[index - 1]));
}

// Reads what was kept. Throws when it is no such file, so that nobody writes over runs that could still be saved.
export function read(text: string): PhonePractice {
  const kept = JSON.parse(text) as PhonePractice;
  if (kept?.version !== 1 || !Array.isArray(kept.runs)) {
    throw new Error('no practice runs');
  }
  return { ...empty, ...kept };
}
