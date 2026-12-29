// What a Galaxia with drills adds to the driver's practice (round-25: drills). Every part of it can be missing.

import type { PracticeRun, PracticeState } from './types';

export interface Drill {
  kind: string;
  // Whether as many as possible count, or the time that a number of them takes.
  goal: 'count' | 'time';
  presses: number; // The number that ends it. 0 is as many as fit in the time.
  counts: 'press' | 'sensor';
  words?: string;
}

export interface DrillNow {
  kind: string;
  count: number;
  goal: 'count' | 'time';
  target?: { name: string; number: number; since: number } | null;
  last?: number;
  problem?: string;
}

export interface DrillPart { id: string; name: string; seconds?: number; drill?: Drill | null }

export interface PracticeStateWithDrills extends PracticeState {
  parts: DrillPart[];
  drill?: DrillNow | null;
  startsInSec?: number;
}

export interface PracticeRunWithDrill extends PracticeRun {
  drill?: { id: string; version: number; kind?: string; name: string; finished: boolean } | null;
  result?: { value: number; unit: string; better: 'more' | 'less'; text: string } | null;
  best?: { value: number; runId: number; text: string } | null;
  standing?: { best: boolean; words: string } | null;
}
