// What a driver's practice shows: its clock between two words from the field, and what the runs say about a driver.

import { type FieldUse, withoutEvent } from './field-use';
import type { GameView, PracticeRun, PracticeState } from '@/api/types';

// A Galaxia from before 2026-12-29 has no practice, and then the match is shown as before. So it is while another match
// is on the field.
export function practiceComesFirst(practice: PracticeState | undefined, use: FieldUse): boolean {
  return practice !== undefined && practice.state !== 'busy' && (practice.active || withoutEvent(use));
}

export function isUnderWay(practice: PracticeState | undefined): boolean {
  return practice?.state === 'running' || practice?.state === 'countdown';
}

// The field says how long is left when something changes, and the phone counts on from there.
export function secondsLeft(practice: PracticeState, heardAt: number, now: number): number {
  if (!isUnderWay(practice)) {
    return Math.max(0, Math.ceil(practice.runSec ?? practice.remainingSec ?? 0));
  }
  const gone = Math.max(0, now - heardAt) / 1000;
  return Math.max(0, Math.ceil((practice.remainingSec ?? 0) - gone));
}

// Seconds between one mark and the next. The way to the first one is no whole cycle.
export function cyclesOf(marks: number[] | null | undefined): number[] {
  const sorted = [...(marks ?? [])].sort((a, b) => a - b);
  return sorted.slice(1).map((mark, index) => mark - sorted[index]);
}

export function average(numbers: number[]): number | null {
  return numbers.length === 0 ? null : numbers.reduce((sum, number) => sum + number, 0) / numbers.length;
}

// The points of the alliances that had a robot in the run. The others' are not the driver's.
export function pointsOf(game: Pick<GameView, 'alliances'> | undefined, run: Pick<PracticeRun, 'teams' | 'score'>): number {
  return (game?.alliances ?? []).reduce((sum, alliance, index) => {
    const letter = index === 0 ? 'R' : 'B';
    const played = Object.entries(run.teams).some(([station, team]) => station.startsWith(letter) && team > 0);
    return played ? sum + (run.score?.[alliance.id] ?? 0) : sum;
  }, 0);
}

export interface DriverSummary {
  driver: string;
  runs: number;
  seconds: number;
  bestPoints: number;
  bestCycle: number | null;
  averageCycle: number | null;
}

// One line for each driver, the one who drove last first. The runs come newest first.
export function byDriver(game: Pick<GameView, 'alliances'> | undefined, runs: PracticeRun[]): DriverSummary[] {
  const drivers = [...new Set(runs.map((run) => run.driver))];
  return drivers.map((driver) => {
    const own = runs.filter((run) => run.driver === driver);
    const cycles = own.flatMap((run) => cyclesOf(run.marks));
    return {
      driver, runs: own.length, seconds: own.reduce((sum, run) => sum + run.seconds, 0),
      bestPoints: Math.max(0, ...own.map((run) => pointsOf(game, run))),
      bestCycle: cycles.length === 0 ? null : Math.min(...cycles), averageCycle: average(cycles),
    };
  });
}

// Whether the run brought its driver more points than every earlier one of the same kind. A first run is no record.
export function isRecord(game: Pick<GameView, 'alliances'> | undefined, runs: PracticeRun[], run: PracticeRun): boolean {
  const earlier = runs.filter((other) => other.id < run.id && other.driver === run.driver && other.part === run.part);
  const points = pointsOf(game, run);
  return points > 0 && earlier.length > 0 && earlier.every((other) => pointsOf(game, other) < points);
}
