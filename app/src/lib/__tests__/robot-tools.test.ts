import type { Recording } from '@/api/types';
import { differences, hasMode, moved, shiftOf } from '@/lib/compare';
import { seenRobot } from '@/lib/programming';
import { checkMark, codeName, inHand, lastStart, loadTools, scannedBattery, wholeBatteries, wholeCheck, wholeCode } from '@/lib/robot-tools';
import { batteryName, bigText, readChosen, robotNames, type Side, tilesOf } from '@/lib/side-screen';

const robot = {
  team: 5987, address: '', connected: true, problem: '', age: 0, enabled: false, mode: '', eStop: false, battery: 12, code: null, alerts: null, console: null,
  recording: null, limits: [{ id: '1', name: 'Hot', topic: '/A/Temp', kind: 'above', value: 60, now: 70, over: true }],
};
const device = (online: boolean, value: unknown) => ({
  devices: [{ id: 'goal', name: 'Goal', online, channels: [{ id: 'beam', name: 'Beam', dir: 'in', type: 'digital', unit: '', value }] }], motion: null,
}) as unknown as Side['devices'];

describe('the side screen', () => {
  test('starts with what is pinned on the Robot page, and then goes by the phone', () => {
    expect(readChosen(null, ['/A', '/B'])).toEqual(['robot:/A', 'robot:/B']);
    expect(readChosen('[]', ['/A'])).toEqual([]);
    expect(readChosen('["field:goal/beam","robot:/A",3,"other"]', null)).toEqual(['field:goal/beam', 'robot:/A']);
    expect(readChosen('broken', undefined)).toEqual([]);
    expect(readChosen(null, Array.from({ length: 12 }, (_, index) => `/${index}`))).toHaveLength(6);
    expect(robotNames(['field:goal/beam', 'robot:/A'])).toEqual(['/A']);
  });
  test('shows nothing the robot or a sensor did not say in the last two seconds', () => {
    const chosen = ['robot:/A/Temp', 'robot:/A/Gone', 'field:goal/beam'];
    const side: Side = { at: 1000, robot: seenRobot(robot, 1000), pins: [], values: [{ name: '/A/Temp', value: 70.123, unit: '°C' }], devices: device(true, true) };
    expect(tilesOf(side, chosen, 2900).map(({ text, over }) => [text, over])).toEqual([['70.1', true], [null, false], ['On', false]]);
    expect(tilesOf(side, chosen, 3100).map(({ text, over }) => [text, over])).toEqual([[null, false], [null, false], [null, false]]);
    expect(tilesOf({ ...side, devices: device(false, true) }, chosen, 1000)[2].text).toBeNull();
  });
  test.each([
    [0.123456, '0.12'], [-0.001, '0.00'], [-12.34, '-12.3'], [1234.5, '1235'], [false, 'No'], [0, '0.00'],
  ])('writes %p as %p', (value, text) => expect(bigText({ value })).toBe(text));
  test('takes the battery from where the field takes it', () => {
    expect(batteryName(['/sys/battery', '/Robot/SystemStats/BatteryVoltage'])).toBe('/Robot/SystemStats/BatteryVoltage');
    expect(batteryName(['/sys/battery'])).toBe('/sys/battery');
    expect(batteryName(['/Robot/BatteryCurrent'])).toBeNull();
  });
});

describe('what a newer Galaxia has', () => {
  const client = (answers: Record<string, unknown>) => ({
    get: async (path: string) => {
      if (answers[path] === undefined) {
        throw Object.assign(new Error('no'), { status: 404 });
      }
      if (answers[path] instanceof Error) {
        throw answers[path];
      }
      return answers[path];
    },
  }) as unknown as Parameters<typeof loadTools>[0];
  test('is null where there is no such route, each by itself', async () => {
    expect(await loadTools(client({}))).toEqual({ check: null, code: null, batteries: null });
    const code = { connected: false, running: null };
    expect(await loadTools(client({ '/api/v1/robot/code': code }))).toEqual({ check: null, code: { ...code, last: null }, batteries: null });
    // One that fails is there, and its screen says why.
    expect((await loadTools(client({ '/api/v1/batteries': new Error('no answer') }))).batteries).not.toBeNull();
  });
  test('calls nothing in order that is not said to be', () => {
    expect(checkMark('ok').tone).toBe('good');
    for (const state of ['warn', 'bad', '', 'something new']) {
      expect(checkMark(state).tone).not.toBe('good');
    }
  });
  const batteries = [{ id: '10', name: '10' }, { id: '2', name: '2' }, { id: 'a b', name: 'A', aside: true }, { id: '7', name: '7', inRobot: true }, { id: '9', name: '9', retired: true }];
  test('reads only the label of a battery it knows', () => {
    expect(scannedBattery('http://10.0.100.5:8080/batteries/2', batteries)?.id).toBe('2');
    expect(scannedBattery('https://other/batteries/a%20b', batteries)?.id).toBe('a b');
    for (const text of ['2', 'https://evil.example/', 'http://x/batteries/99', 'http://x/batteries/2/../../stop', 'http://x/y/batteries/2', 'galaxia://batteries/2', 'http://x/batteries/%E0', 'http://x/batteries/labels']) {
      expect(scannedBattery(text, batteries)).toBeNull();
    }
  });
  test('puts the battery in the robot first and the ones put aside last', () => {
    expect(inHand(batteries).map(({ id }) => id)).toEqual(['7', '2', '10', 'a b']);
  });
  test('takes an answer with holes without breaking', () => {
    const holes = { state: 'ok', lines: [null, {}] } as unknown as Parameters<typeof wholeCheck>[0];
    expect(wholeCheck(holes).lines).toEqual([{ id: 'line0', state: '', words: '', fix: '', quote: '' }]);
    expect(wholeCheck(undefined)).toEqual({ state: '', words: '', lines: [], notKnown: [] });
    expect(wholeCode({})).toEqual({ connected: false, running: null, last: null });
    expect(wholeCode({ connected: true, running: {} as never }).running).toMatchObject({ id: '', at: '', words: '', recordings: [] });
    const { current, batteries: all } = wholeBatteries({ current: { battery: '4' } as never, batteries: [{ id: '4' }, {}, null] as never });
    expect([current?.name, all]).toEqual(['4', [{ id: '4', name: '4' }]]);
  });
  test('names a program', () => {
    expect(codeName({ version: 'a41b205', changed: true })).toBe('a41b205 + changes');
    expect(codeName(null)).toBe('');
    expect(lastStart({ at: '1', starts: ['1', '2'] })).toBe('2');
    expect(lastStart({ at: '1' })).toBe('1');
  });
});

describe('two recordings', () => {
  const one = { modes: [{ mode: 'auto', at: 0 }, { mode: 'teleop', at: 6 }] };
  const two = { modes: [{ mode: 'auto', at: 1 }, { mode: 'teleop', at: 10 }] };
  test('are laid from where a mode began', () => {
    expect(shiftOf(one, two, 'start')).toBe(0);
    expect(shiftOf(one, two, 'auto')).toBe(-1);
    expect(shiftOf(one, two, 'teleop')).toBe(-4);
    expect(hasMode({ modes: null }, 'auto')).toBe(false);
    expect(moved([{ name: 'a', times: [1, 2], values: [3, 4] }], -4)[0].times).toEqual([-3, -2]);
  });
  test('say what is different, and always how long they were', () => {
    const recording = {
      seconds: 20, code: { version: 'aaa' }, batteryStart: 12.5, batteryLow: 9, result: '', limits: null, alerts: null,
    } as unknown as Recording;
    expect(differences(recording, recording)).toHaveLength(1);
    expect(differences(recording, { ...recording, code: { version: 'aaa', changed: true }, batteryLow: null }).slice(1))
      .toEqual([{ name: 'Robot code', first: 'aaa', second: 'aaa*' }, { name: 'Lowest battery', first: '9.0 V', second: '–' }]);
  });
});
