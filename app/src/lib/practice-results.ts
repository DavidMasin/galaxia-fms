// What a run is worth, the best before it, and how a driver goes on from run to run. It holds for the runs of the field
// and for those of the stopwatch on the phone.

import type { GameView, PracticeRun } from '@/api/types';
import type { PracticeRunWithDrill } from '@/api/types-app-practice';
import { average, cyclesOf, pointsOf } from './practice-runs';

type Game = Pick<GameView, 'alliances'> | undefined;

export type Unit = 'points' | 'count' | 'seconds' | 'other';

export interface Result {
  value: number;
  better: 'more' | 'less';
  unit: Unit;
  // Only runs with the same key are compared with one another.
  key: string;
  // How the field itself says it.
  text?: string;
}

// The stopwatch's exercises are named count:<seconds>, race:<laps> and clock.
const isRace = (part: string) => part.startsWith('race:');

export function resultOf(game: Game, run: PracticeRun): Result | null {
  const { drill, result } = run as PracticeRunWithDrill;
  if (drill) {
    // The field leaves the result out when a drill was ended early.
    return result == null ? null : {
      value: result.value, better: result.better, text: result.text, key: `${drill.id}/${drill.version}/${result.unit}`,
      unit: result.unit === 's' || result.unit === 'seconds' ? 'seconds' : 'other',
    };
  }
  const marks = run.marks ?? [];
  if (isRace(run.part)) {
    return run.stopped || marks.length === 0 ? null : { value: Math.max(...marks), better: 'less', unit: 'seconds', key: run.part };
  }
  const points = pointsOf(game, run);
  if (points > 0) {
    return { value: points, better: 'more', unit: 'points', key: `${run.part}/points` };
  }
  // One that was ended early had less time than the others, and without an end of its own a longer run is always better.
  return run.stopped || marks.length === 0 || run.part === 'free' || run.part === 'clock'
    ? null : { value: marks.length, better: 'more', unit: 'count', key: `${run.part}/count` };
}

export const beats = (one: Result, other: Result) => (one.better === 'more' ? one.value > other.value : one.value < other.value);

const sameDriver = (one: PracticeRun, other: PracticeRun) => (
  one.driver.trim().toLowerCase() === other.driver.trim().toLowerCase());

export interface Standing { result: Result; best: Result | null; isBest: boolean }

// How a run stands against the driver's earlier ones of the same kind. A first run is no record, and without a name
// nobody knows whose best it would be.
export function standingOf(game: Game, runs: PracticeRun[], run: PracticeRun): Standing | null {
  const result = resultOf(game, run);
  if (result === null) {
    return null;
  }
  const { best: told, standing } = run as PracticeRunWithDrill;
  if (standing) {
    return { result, best: told ? { ...result, value: told.value, text: told.text } : null, isBest: standing.best };
  }
  if (run.driver.trim() === '') {
    return { result, best: null, isBest: false };
  }
  let best: Result | null = null;
  for (const other of runs) {
    const earlier = other.id < run.id && sameDriver(other, run) ? resultOf(game, other) : null;
    if (earlier !== null && earlier.key === result.key && (best === null || beats(earlier, best))) {
      best = earlier;
    }
  }
  return { result, best, isBest: best !== null && beats(result, best) };
}

export interface ProgressPoint { run: PracticeRun; value: number; text?: string }
export interface Progress {
  key: string;
  name: string;
  measure: Unit | 'cycle';
  better: 'more' | 'less';
  points: ProgressPoint[]; // The oldest first.
  best: number; // The place of the best one in points.
}

const mostPoints = 40;

// The lines of one driver, each with at least two runs, the one with the last run first. The runs come newest first.
export function progressOf(game: Game, runs: PracticeRun[]): Progress[] {
  const lines = new Map<string, Progress>();
  const add = (key: string, run: PracticeRun, value: number, measure: Progress['measure'], better: Progress['better'], text?: string) => {
    const line = lines.get(key) ?? { key, name: run.partName, measure, better, points: [], best: 0 };
    lines.set(key, line);
    if (line.points.length < mostPoints) {
      line.points.push({ run, value, text });
    }
  };
  for (const run of runs) {
    const result = resultOf(game, run);
    if (result !== null) {
      add(result.key, run, result.value, result.unit, result.better, result.text);
    }
    const cycle = average(cyclesOf(run.marks));
    // Where the number or the time of the cycles is the result, their average says the same once more.
    if (cycle !== null && (result === null || result.unit === 'points') && !(run as PracticeRunWithDrill).drill && !isRace(run.part)) {
      add(`${run.part}/cycle`, run, cycle, 'cycle', 'less');
    }
  }
  return [...lines.values()].filter((line) => line.points.length > 1).map((line) => {
    const points = [...line.points].reverse();
    const better = (one: number, other: number) => (line.better === 'more' ? one > other : one < other);
    return { ...line, points, best: points.reduce((best, point, index) => (better(point.value, points[best].value) ? index : best), 0) };
  });
}
