import type { RobotNow } from '@/api/types';
import { batteryNow, endsOf, found, hasProgramming, heldLine, ifThere, isFresh, lasted, letInBody, mayAnswer, onlyHere, recordingTitle, robotState, seenRobot, seriesQuery, splitName, valueText } from '@/lib/programming';

const robot = (values: Partial<RobotNow> = {}) => ({
  team: 5987, address: '', connected: true, problem: '', age: 0.1, enabled: true, mode: 'teleop', eStop: false, battery: 12, code: null,
  alerts: null, console: null, limits: null, recording: null, ...values,
}) as RobotNow;
const at = 1000000;

test('what the robot said is not known after two seconds, whatever it was', () => {
  const seen = seenRobot(robot(), at);
  expect(robotState(seen, at + 1500)).toEqual({ text: 'Enabled, teleop', tone: 'warn' });
  expect(robotState(seen, at + 2000)).toEqual({ text: 'Not known', tone: 'muted' });
  expect(isFresh(seenRobot(robot({ age: 2.5 }), at), at)).toBe(false);
  expect(isFresh(seenRobot(robot({ age: null }), at), at)).toBe(false);
  expect(robotState(seenRobot(robot({ connected: false }), at), at).text).toBe('Not connected');
});

test('no state of the robot is green', () => {
  for (const values of [{}, { enabled: false }, { enabled: null }, { eStop: true }, { connected: false }, { mode: '' }]) {
    expect(robotState(seenRobot(robot(values), at), at).tone).not.toBe('good');
  }
  expect(robotState(seenRobot(robot({ enabled: null }), at), at).text).toBe('Not known');
  expect(robotState(seenRobot(robot({ eStop: true }), at), at).text).toBe('E-stopped');
});

test('an older Galaxia gives nothing, and other trouble stays trouble', async () => {
  const fails = (status: number) => async () => { throw Object.assign(new Error('no'), { status }); };
  await expect(ifThere(fails(404))).resolves.toBeNull();
  await expect(ifThere(fails(403))).rejects.toThrow('no');
});

test('values, names and times in words', () => {
  expect(valueText({ value: 41.23456, unit: 'C' })).toBe('41.235 C');
  expect(valueText({ value: false })).toBe('No');
  expect(valueText({ value: [1, 2.00001] })).toBe('1, 2');
  expect(valueText({ value: 'x'.repeat(500) })).toHaveLength(60);
  expect(valueText({ value: null })).toBe('');
  expect(splitName('/Robot/Arm/Temp')).toEqual({ last: 'Temp', folder: '/Robot/Arm' });
  expect(splitName('Temp')).toEqual({ last: 'Temp', folder: '' });
  expect(seriesQuery(['/A b', '/C'], { seconds: 30 })).toBe('name=%2FA%20b&name=%2FC&seconds=30');
  expect(lasted(32.4)).toBe('32 s');
  expect(lasted(125)).toBe('2:05 min');
  expect(recordingTitle({ title: '', modes: [{ mode: 'auto', at: 0 }, { mode: 'teleop', at: 15 }, { mode: 'auto', at: 30 }] })).toBe('Autonomous, teleop');
  expect(recordingTitle({ title: '', modes: null })).toBe('Recording');
});

test('the battery may be a little older than the rest, and no more', () => {
  expect(batteryNow(seenRobot(robot({ batteryAge: 3 }), at), at)).toBe(12);
  expect(batteryNow(seenRobot(robot({ batteryAge: 9 }), at), at)).toBeNull();
  expect(batteryNow(seenRobot(robot(), at), at + 3000)).toBeNull();
});

test('a recording is searched on the phone, the robot now by the field', () => {
  const values = [{ name: '/Robot/Arm/Temp' }, { name: '/Robot/Arm/Speed' }, { name: '/Robot/Elbow/Temp' }];
  expect(found(values, 'arm temp', 5)).toEqual({ total: 1, values: [values[0]] });
  expect(found(values, '', 2)).toEqual({ total: 3, values: values.slice(0, 2) });
  expect(found({ total: 812, values }, 'zzz', 5)).toEqual({ total: 812, values });
});

test('a computer is let in for a week unless somebody chose, and a driver station without an end', () => {
  expect(endsOf({ wants: ['robot'] }, undefined)).toBe('week');
  expect(endsOf({ wants: ['robot'] }, '')).toBe('');
  expect(endsOf({ wants: null }, 'tonight')).toBe('tonight');
  expect(endsOf({ wants: ['robot', 'field_mode'] }, 'tonight')).toBe('');
});

test('nothing is let in without a code to compare', () => {
  expect(mayAnswer({ mayLetIn: true, code: 'ABCD-EFGH' })).toBe(true);
  expect(mayAnswer({ mayLetIn: true, code: ' ' })).toBe(false);
  expect(mayAnswer({ mayLetIn: false, code: 'ABCD-EFGH' })).toBe(false);
});

test('the row is there when the field has one of the two', async () => {
  const client = (answers: Record<string, number>) => ({
    get: async (path: string) => {
      if (answers[path] !== 200) {
        throw Object.assign(new Error('no'), { status: answers[path] });
      }
      return {};
    },
  }) as never;
  const [robotPath, benchPath, computersPath] = ['/api/v1/robot', '/api/v1/bench', '/api/v1/computers'];
  await expect(hasProgramming(client({ [robotPath]: 404, [benchPath]: 404, [computersPath]: 404 }), true, true)).resolves.toBe(false);
  await expect(hasProgramming(client({ [robotPath]: 200 }), true, false)).resolves.toBe(true);
  await expect(hasProgramming(client({ [robotPath]: 404, [benchPath]: 404, [computersPath]: 502 }), true, true)).resolves.toBe(true);
  await expect(hasProgramming(client({ [benchPath]: 404 }), false, false)).resolves.toBe(false);
});

test('letting in sends back what the person saw', () => {
  const computer = { key: 'k', name: 'DS', address: '', code: 'ABCD-EFGH', wants: ['robot', 'field_mode'], text: '', since: '', mayLetIn: true, why: '' };
  expect(letInBody(computer, '')).toEqual({ letIn: true, ends: '', code: 'ABCD-EFGH', wants: ['robot', 'field_mode'] });
  expect(endsOf({ wants: ['robot'], station: true }, 'week')).toBe('');
});

test('a driver station that asks for the robot is let in on one page only', () => {
  const asking = [{ key: 'station' }, { key: 'guard' }];
  const waiting = { key: 'station', name: '', address: '', code: 'A', wants: null, text: '', since: '', mayLetIn: true, why: '' };
  expect(onlyHere(asking, { waiting: [waiting], computers: null, simulated: false })).toEqual([{ key: 'guard' }]);
  expect(onlyHere(asking, null)).toEqual(asking);
});

test('a value holds until the robot says another one, and no longer than the robot was heard', () => {
  expect(heldLine([0, 5], [1, 3], 8)).toEqual([[{ x: 0, y: 1 }, { x: 5, y: 1 }, { x: 5, y: 3 }, { x: 8, y: 3 }]]);
  expect(heldLine([0, 5, 6], [1, null, 2], 6)).toEqual([[{ x: 0, y: 1 }, { x: 5, y: 1 }], [{ x: 6, y: 2 }]]);
  expect(heldLine([], [], 6)).toEqual([]);
});
