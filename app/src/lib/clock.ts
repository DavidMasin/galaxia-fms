// What a match clock shows. The phases come from the game that is active on the field.

import type { GameView, MatchTime, Phase } from '@/api/types';

export type MatchState = 'pre' | 'countdown' | 'running' | 'post' | 'timeout' | 'after_timeout';

const states: MatchState[] = ['pre', 'countdown', 'running', 'post', 'timeout', 'after_timeout'];

export function matchState(time: MatchTime | undefined): MatchState {
  return states[time?.MatchState ?? 0] ?? 'pre';
}

// The run of phases around one in which robots are in the same state. Clocks count down to the end of it, so a
// game whose driver period has several phases still shows one countdown.
export function stretchAt(phases: Phase[], index: number): { robots: string; start: number; end: number } | null {
  const phase = phases[index];
  if (!phase) {
    return null;
  }
  let first = index;
  while (first > 0 && phases[first - 1].robots === phase.robots) {
    first--;
  }
  let last = index;
  while (last < phases.length - 1 && phases[last + 1].robots === phase.robots) {
    last++;
  }
  return { robots: phase.robots, start: phases[first].start, end: phases[last].start + phases[last].duration };
}

export function countdownSeconds(game: GameView | undefined, time: MatchTime | undefined): number {
  const phases = game?.phases ?? [];
  switch (matchState(time)) {
    case 'pre':
    case 'countdown': {
      const stretch = stretchAt(phases, 0);
      return stretch === null ? 0 : Math.round(stretch.end - stretch.start);
    }
    case 'running': {
      if (time!.RemainingSec !== undefined) {
        return Math.max(0, Math.ceil(time!.RemainingSec));
      }
      const stretch = stretchAt(phases, time!.PhaseIndex);
      return stretch === null || stretch.robots === 'disabled'
        ? 0
        : Math.max(0, Math.ceil(stretch.end - time!.MatchTimeSec));
    }
    case 'timeout':
      return Math.max(0, Math.ceil(time!.TimeoutDurationSec - time!.MatchTimeSec));
    default:
      return 0;
  }
}

export function clockText(seconds: number): string {
  return `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')}`;
}

// With tenths, for a time that is over.
export function exactText(seconds: number): string {
  const tenths = Math.floor(seconds * 10 + 1e-6);
  return `${clockText(Math.floor(tenths / 10))}.${tenths % 10}`;
}

export function currentPhase(game: GameView | undefined, time: MatchTime | undefined): Phase | null {
  return matchState(time) === 'running' ? (game?.phases[time!.PhaseIndex] ?? null) : null;
}
