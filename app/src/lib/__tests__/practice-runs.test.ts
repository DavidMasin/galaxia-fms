import type { GameView, PracticeRun, PracticeState } from '@/api/types';
import { countdownSeconds, exactText } from '@/lib/clock';
import { currentTab, firstPage, readUse, tabsFor } from '@/lib/field-use';
import { byDriver, countsUp, cyclesIn, cyclesOf, hasTargets, phaseOf, pointsOf, practiceComesFirst, secondsLeft } from '@/lib/practice-runs';

const game = { alliances: [{ id: 'red' }, { id: 'blue' }], phases: [] } as unknown as GameView;
const run = (id: number, driver: string, red: number, more: Partial<PracticeRun> = {}): PracticeRun => ({
  id, driver, startedAt: '2026-12-29T18:00:00Z', teams: { R1: 5987 }, part: 'match', partName: 'Whole match', seconds: 100,
  plannedSeconds: 160, stopped: false, score: { red, blue: 50 }, minBattery: 11, linkLostSec: 0, ...more,
});
const state = (change: Partial<PracticeState>) => ({ active: true, state: 'ready', remainingSec: 60, ...change }) as PracticeState;

describe('practice runs', () => {
  test('a cycle is the time between two marks, in whatever order they came', () => {
    expect(cyclesOf([30, 10, 18])).toEqual([8, 12]);
    expect(cyclesOf([10])).toEqual([]);
    expect(cyclesOf(null)).toEqual([]);
    expect(cyclesIn({ ...run(1, 'Noa', 0, { marks: [1, 3] }), drill: { id: 'a', version: 1, kind: 'targets', name: 'A', finished: true } })).toEqual([]);
  });

  test('only the alliance of the robot counts', () => {
    expect(pointsOf(game, run(1, 'Noa', 12))).toBe(12);
    expect(pointsOf(game, run(1, 'Noa', 12, { teams: { R1: 5987, B1: 1690 } }))).toBe(62);
    expect(pointsOf(game, run(1, 'Noa', 12, { score: null }))).toBe(0);
  });

  test('are added up for each driver', () => {
    const runs = [run(3, 'Noa', 20, { marks: [10, 16] }), run(2, 'Dan', 5), run(1, 'Noa', 12, { marks: [10, 20] })];
    expect(byDriver(game, runs)).toEqual([
      { driver: 'Noa', runs: 2, seconds: 200, bestPoints: 20, bestCycle: 6, averageCycle: 8 },
      { driver: 'Dan', runs: 1, seconds: 100, bestPoints: 5, bestCycle: null, averageCycle: null },
    ]);
  });
});

describe('the practice clock', () => {
  test('counts on from what the field said, and only while something runs', () => {
    expect(secondsLeft(state({ state: 'running' }), 1000, 4500)).toBe(57);
    expect(secondsLeft(state({ state: 'running' }), 1000, 99000)).toBe(0);
    expect(secondsLeft(state({ state: 'countdown' }), 1000, 4500)).toBe(60);
    expect(secondsLeft(state({}), 1000, 99000)).toBe(60);
    expect(secondsLeft(state({ runSec: 163 }), 1000, 99000)).toBe(163);
    expect(secondsLeft(state({ state: 'running' }), 1000, 900)).toBe(60);
  });

  test('a drill has no phases of a match, and its clock counts up where the time counts', () => {
    const parts = [
      { id: 'match', name: 'Whole match' }, { id: 'drill:a', name: 'Ten', drill: { kind: 'fastest', goal: 'time', presses: 10, counts: 'press' } },
      { id: 'drill:b', name: 'Follow', drill: { kind: 'targets', goal: 'time', presses: 10, counts: 'press' } },
    ];
    const on = (part: string) => state({ state: 'running', phase: 'Transition', part, parts } as Partial<PracticeState>);
    expect([on('match'), on('drill:a'), on('drill:b')].map((one) => [phaseOf(one), countsUp(one), hasTargets(one)])).toEqual([
      ['Transition', false, false], ['', true, false], ['', true, true],
    ]);
    expect(exactText(3.06)).toBe('0:03.0');
    expect(exactText(62.1)).toBe('1:02.1');
  });

  test('the time left that the field names wins over the phases', () => {
    const time = { MatchState: 2, MatchTimeSec: 5, PhaseIndex: 0, PhaseId: '', TimeoutDurationSec: 0 };
    expect(countdownSeconds(game, { ...time, RemainingSec: 594.2 })).toBe(595);
    expect(countdownSeconds(game, time)).toBe(0);
  });
});

describe('what the field is used for', () => {
  test('an older field looks as before', () => {
    expect(tabsFor(readUse(undefined), true)).toEqual(['field', 'match', 'score', 'event', 'more']);
    expect(firstPage('', true)).toBe('/field');
    expect(practiceComesFirst(undefined, 'practice')).toBe(false);
  });

  test('the tournament stands aside in practice, and its screens then belong to More', () => {
    const tabs = tabsFor('practice', false);
    expect(tabs).toEqual(['field', 'match', 'score', 'more']);
    expect(currentTab(['(tabs)', 'event', 'rankings'], tabs)).toBe('more');
    expect(firstPage('practice', false)).toBe('/match');
  });

  test('programming has a tab of its own only where its screens are', () => {
    const tabs = tabsFor('programming', true);
    expect(currentTab(['(tabs)', 'more', 'programming', 'robot'], tabs)).toBe('programming');
    expect(currentTab(['(tabs)', 'more', 'devices'], tabs)).toBe('more');
    expect(firstPage('programming', true)).toBe('/more/programming');
    expect(firstPage('programming', false)).toBe('/field');
  });

  test('another match on the field is shown instead of the practice', () => {
    expect(practiceComesFirst(state({ state: 'busy' }), 'practice')).toBe(false);
    expect(practiceComesFirst(state({ active: false }), 'event')).toBe(false);
    expect(practiceComesFirst(state({ active: false }), 'programming')).toBe(true);
  });
});
