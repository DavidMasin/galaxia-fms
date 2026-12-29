import {
  begin, changeRun, countInMs, empty, end, exerciseOf, lapsOf, longestSec, type PhonePractice, press, read, removeRun, settle, unpress,
} from '@/lib/practice-phone';

const start = 1_000_000;
const go = start + countInMs;
const running = (exercise = exerciseOf('count', 60), driver = ' Noa '): PhonePractice => begin({ ...empty, exercise, driver }, start);
const at = (seconds: number) => go + seconds * 1000;

describe('the stopwatch on the phone', () => {
  test('counts in first, and a press before the start counts for nothing', () => {
    expect(press(running(), start + 1000).current!.marks).toEqual([]);
    expect(press(running(), at(2.5)).current!.marks).toEqual([2.5]);
  });

  test('a second start does not take the first one away', () => {
    const practice = running();
    expect(begin(practice, start + 500)).toBe(practice);
  });

  test('a count ends by itself, also when the app was away', () => {
    const practice = settle(press(running(), at(10)), at(500));
    expect(practice.current).toBeNull();
    expect(practice.runs[0]).toMatchObject({ driver: 'Noa', seconds: 60, plannedSeconds: 60, stopped: false, marks: [10], part: 'count:60' });
  });

  test('a press after the end is not in the run', () => {
    const practice = press(press(running(), at(10)), at(60.2));
    expect(practice.runs[0].marks).toEqual([10]);
    expect(practice.current).toBeNull();
  });

  test('a race ends with its last lap', () => {
    const practice = [5, 11.234, 16].reduce((now, seconds) => press(now, at(seconds)), running(exerciseOf('race', 3)));
    expect(practice.runs[0]).toMatchObject({ seconds: 16, stopped: false, marks: [5, 11.23, 16] });
    expect(lapsOf(practice.runs[0]).map((lap) => Number(lap.toFixed(2)))).toEqual([5, 6.23, 4.77]);
  });

  test('a press can be taken back', () => {
    expect(unpress(press(press(running(), at(1)), at(2))).current!.marks).toEqual([1]);
  });

  test('broken off before the start it leaves no run, and after it a stopped one', () => {
    expect(end(running(), start + 1000)).toMatchObject({ current: null, runs: [] });
    expect(end(running(), at(20)).runs[0]).toMatchObject({ seconds: 20, stopped: true });
    expect(end(running(exerciseOf('clock')), at(20)).runs[0]).toMatchObject({ seconds: 20, stopped: false });
  });

  test('a forgotten clock ends', () => {
    expect(settle(running(exerciseOf('clock')), at(longestSec * 5)).runs[0].seconds).toBe(longestSec);
    expect(settle(running(exerciseOf('race', 3)), at(longestSec * 5)).runs[0].stopped).toBe(true);
  });

  test('a run can be changed and removed', () => {
    const practice = end(running(), at(20));
    const { id } = practice.runs[0];
    expect(changeRun(practice, id, { note: 'slow gate' }).runs[0].note).toBe('slow gate');
    expect(removeRun(practice, id).runs).toEqual([]);
  });

  test('is read back as it was, and nothing else is taken for it', () => {
    const practice = end(running(), at(20));
    expect(read(JSON.stringify(practice))).toEqual(practice);
    expect(() => read('')).toThrow();
    expect(() => read('{}')).toThrow();
  });
});
