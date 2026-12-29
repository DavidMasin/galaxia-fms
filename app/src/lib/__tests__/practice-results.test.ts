import type { GameView, PracticeRun } from '@/api/types';
import type { PracticeRunWithDrill, PracticeStateWithDrills } from '@/api/types-app-practice';
import { progressOf, resultOf, standingOf } from '@/lib/practice-results';
import { countsUp, secondsGone, startsIn } from '@/lib/practice-runs';

const game = { alliances: [{ id: 'red' }, { id: 'blue' }], phases: [] } as unknown as GameView;
const run = (id: number, driver: string, red: number, more: Partial<PracticeRunWithDrill> = {}): PracticeRun => ({
  id, driver, startedAt: '2026-12-29T18:00:00Z', teams: { R1: 5987 }, part: 'match', partName: 'Whole match', seconds: 100,
  plannedSeconds: 160, stopped: false, score: { red, blue: 50 }, minBattery: 11, linkLostSec: 0, ...more,
});
const drill = (id: number, value: number | null, version = 1) => run(id, 'Noa', 0, {
  part: 'drill:a', partName: 'Gate', drill: { id: 'a', version, name: 'Gate', finished: value !== null },
  result: value === null ? null : { value, unit: 's', better: 'less', text: `${value} s` },
});

describe('what a run is worth', () => {
  test('points where there are any, otherwise what was counted', () => {
    expect(resultOf(game, run(1, 'Noa', 12))).toMatchObject({ value: 12, unit: 'points' });
    expect(resultOf(game, run(1, 'Noa', 0, { marks: [1, 2, 3] }))).toMatchObject({ value: 3, unit: 'count', better: 'more' });
    expect(resultOf(game, run(1, 'Noa', 0))).toBeNull();
  });

  test('a count is worth nothing when the time was not the same for everybody', () => {
    expect(resultOf(game, run(1, 'Noa', 0, { marks: [1, 2], stopped: true }))).toBeNull();
    expect(resultOf(game, run(1, 'Noa', 0, { marks: [1, 2], part: 'free' }))).toBeNull();
    expect(resultOf(game, run(1, 'Noa', 0, { marks: [1, 2], part: 'clock' }))).toBeNull();
  });

  test('the best is that of the same driver in the same part', () => {
    const runs = [run(4, 'noa ', 20), run(3, 'Dan', 90), run(2, 'Noa', 95, { part: 'auto' }), run(1, 'Noa', 12)];
    expect(standingOf(game, runs, runs[0])).toMatchObject({ isBest: true, best: { value: 12 } });
    expect(standingOf(game, runs, runs[1])).toMatchObject({ isBest: false, best: null });
    expect(standingOf(game, [run(2, 'Noa', 12), run(1, 'Noa', 12)], run(2, 'Noa', 12))!.isBest).toBe(false);
  });

  test('without a name there is no best', () => {
    expect(standingOf(game, [run(2, '', 20), run(1, '', 12)], run(2, '', 20))).toMatchObject({ best: null, isBest: false });
  });

  test('in a race less is better', () => {
    const race = (id: number, end: number) => run(id, 'Noa', 0, { part: 'race:3', score: null, marks: [5, 11, end] });
    expect(standingOf(game, [race(2, 14), race(1, 16)], race(2, 14))).toMatchObject({ isBest: true, result: { value: 14 }, best: { value: 16 } });
  });

  test('what the field says of a drill goes before what the phone works out', () => {
    const told = { ...drill(9, 7), best: { value: 6, runId: 2, text: '6 s' }, standing: { best: false, words: 'One second more than the best.' } };
    expect(standingOf(game, [told, drill(1, 90)], told)).toMatchObject({ isBest: false, best: { value: 6 } });
    expect(resultOf(game, drill(1, null))).toBeNull();
    // Another version of the drill asks for something else.
    expect(standingOf(game, [drill(2, 7, 2), drill(1, 9, 1)], drill(2, 7, 2))).toMatchObject({ best: null });
  });
});

describe('progress', () => {
  test('goes from the oldest run to the newest and marks the best', () => {
    const [line] = progressOf(game, [run(3, 'Noa', 15), run(2, 'Noa', 20), run(1, 'Noa', 12)]);
    expect(line.points.map(({ value }) => value)).toEqual([12, 20, 15]);
    expect(line.best).toBe(1);
  });

  test('has a line of its own for the cycles, and none for a single run', () => {
    const runs = [run(2, 'Noa', 20, { marks: [10, 16] }), run(1, 'Noa', 12, { marks: [10, 20] }), run(0, 'Noa', 9, { part: 'auto' })];
    expect(progressOf(game, runs).map(({ key, best }) => [key, best])).toEqual([['match/points', 1], ['match/cycle', 1]]);
    expect(progressOf(game, [drill(2, 7), drill(1, 9)])).toMatchObject([{ better: 'less', best: 1 }]);
  });
});

test('a drill for time counts up, and the start is counted down where the field says when it is', () => {
  const state = (change: Partial<PracticeStateWithDrills>) => ({
    state: 'running', part: 'drill:a', elapsedSec: 4.6, parts: [{ id: 'drill:a', name: 'Gate', drill: { kind: 'fastest', goal: 'time', presses: 3, counts: 'press' } }],
    ...change,
  }) as PracticeStateWithDrills;
  expect(countsUp(state({}))).toBe(true);
  expect(countsUp(state({ part: 'match' }))).toBe(false);
  expect(secondsGone(state({}), 1000, 2500)).toBe(6);
  expect(startsIn(state({ state: 'countdown', startsInSec: 3 }), 1000, 1500)).toBe(3);
  expect(startsIn(state({ state: 'countdown' }), 1000, 1500)).toBe(0);
  expect(startsIn(state({ startsInSec: 3 }), 1000, 1500)).toBe(0);
});
