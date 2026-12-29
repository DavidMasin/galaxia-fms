import { readFileSync, readdirSync } from 'fs';
import { join } from 'path';
import { askDemo, DemoField, demoTeam, Refusal, routes } from '@/lib/demo';
import { sendStop, type StopKind } from '@/lib/stop';
import { failedWords } from '@/lib/stop-words';
import { t } from '@/strings';

/* eslint-disable @typescript-eslint/no-explicit-any */
const ask = (field: DemoField, method: string, path: string, body?: unknown) => askDemo(field, method, path, body) as any;

beforeEach(() => jest.useFakeTimers({ now: new Date('2026-12-29T16:00:00Z') }));
afterEach(() => jest.useRealTimers());

test('the demo has no way to a network', () => {
  const here = join(__dirname, '..', 'demo');
  const files = [...readdirSync(here).map((name) => join(here, name)), join(__dirname, '../../api/demo-client.ts')];
  for (const file of files.filter((name) => name.endsWith('.ts'))) {
    const code = readFileSync(file, 'utf8');
    expect(code).not.toMatch(/\bfetch\(|XMLHttpRequest|new WebSocket|field-link|expo-|super\.(request|socket|picture)/);
  }
});

test('every way out of the client is replaced', () => {
  // What the client of a real field sends goes through these three.
  const client = readFileSync(join(__dirname, '../../api/demo-client.ts'), 'utf8');
  for (const method of ['async request<', 'async picture(', 'socket(path']) {
    expect(client).toContain(method);
  }
});

test('no stop of the demo is ever a stop', async () => {
  jest.useRealTimers();
  const field = new DemoField();
  for (const kind of ['estop', 'astop', 'astop_release'] as StopKind[]) {
    for (const target of ['match', 'R1', 'B3']) {
      const result = await sendStop(kind, async () => ask(field, 'POST', '/api/v1/stop', { target, kind }));
      expect(result.outcome).toBe('refused');
      const words = failedWords(true, result);
      expect(`${words.title} ${words.text}`).toMatch(/Demo: this stops nothing.*no robot was stopped/);
    }
  }
});

test('a real field that refuses a stop is never taken for the demo', async () => {
  const refuse = async () => {
    throw { status: 409, message: 'This is the demo.' };
  };
  const result = await sendStop('estop', refuse);
  expect(failedWords(false, result)).toEqual({ title: t.stop.notStopped, text: t.stop.useFieldStop, why: 'This is the demo.', again: true });
  expect(failedWords(false, { outcome: 'driver_stations' })).toEqual({
    title: t.stop.notStopped, text: t.stop.useDriverStation, why: t.stop.whyDriverStations, again: false,
  });
  expect(failedWords(false, { outcome: 'no_answer' }).why).toBe(t.stop.whyNoAnswer);
  expect(failedWords(false, null).why).toBe(t.stop.sending);
});

test('it answers what the app asks for, and refuses the rest in words', () => {
  const field = new DemoField();
  for (const path of [
    'field', 'auth', 'field-use', 'practice', 'practice/runs', 'matches?type=qualification', 'teams', 'rankings', 'alliances', 'match_logs',
    'devices', 'automations', 'automations/log', 'cameras', 'field-app/state', 'field-app/health', 'field-app/network', 'field-app/timer',
    'accounts', 'roles', 'invites', 'auth/devices', 'auth/sessions', 'audit', 'access', 'robot', 'robot/values?search=arm&limit=5', 'robot/recordings',
    'computers', 'bench',
  ]) {
    expect([path, typeof ask(field, 'GET', `/api/v1/${path}`)]).toEqual([path, 'object']);
  }
  expect(() => ask(field, 'GET', '/api/v1/journal')).toThrow(Refusal);
  expect(() => ask(field, 'POST', '/api/v1/accounts', {})).toThrow(/only shows this/);
});

test('what a screen changes in an answer does not change the field', () => {
  const field = new DemoField();
  ask(field, 'GET', '/api/v1/teams').length = 0;
  ask(field, 'GET', '/api/v1/devices').devices.length = 0;
  expect(ask(field, 'GET', '/api/v1/devices').devices.length).toBeGreaterThan(0);
});

test('every match, recording and device in a list can be opened', () => {
  const field = new DemoField();
  for (const { id } of ask(field, 'GET', '/api/v1/matches?type=qualification').matches) {
    expect(ask(field, 'GET', `/api/v1/matches/${id}`).match.id).toBe(id);
  }
  for (const { id } of ask(field, 'GET', '/api/v1/devices').devices) {
    expect(ask(field, 'GET', `/api/v1/devices/${encodeURIComponent(id)}`).device.id).toBe(id);
  }
  const { recordings } = ask(field, 'GET', '/api/v1/robot/recordings');
  expect(recordings.length).toBeGreaterThan(0);
  for (const { id } of recordings) {
    const { values } = ask(field, 'GET', `/api/v1/robot/recordings/${id}/values`);
    const { series } = ask(field, 'GET', `/api/v1/robot/recordings/${id}/series?name=${encodeURIComponent(values[0].name)}`);
    expect(series[0].times.length).toBe(series[0].values.length);
  }
});

test('the robot drives: values, clock and battery move, and stay on the field', () => {
  const field = new DemoField();
  const places = new Set<string>();
  for (let i = 0; i < 400; i++) {
    jest.advanceTimersByTime(500);
    const { robot } = field;
    places.add(`${robot.x.toFixed(1)} ${robot.y.toFixed(1)}`);
    expect(robot.battery).toBeGreaterThan(9);
    expect(robot.battery).toBeLessThan(13.5);
  }
  expect(places.size).toBeGreaterThan(20);
  const { series: [speed] } = ask(field, 'GET', '/api/v1/robot/history?name=/Robot/Drive/Speed&seconds=30');
  expect(speed.values.every((value: unknown) => typeof value === 'number')).toBe(true);
});

test('a run is started, marked, stopped and kept, as on a field', () => {
  const field = new DemoField();
  const before = ask(field, 'GET', '/api/v1/practice/runs').runs.length;
  ask(field, 'POST', '/api/v1/practice/stop', {});
  ask(field, 'POST', '/api/v1/practice/next', {});
  ask(field, 'POST', '/api/v1/practice/start', {});
  jest.advanceTimersByTime(20000);
  ask(field, 'POST', '/api/v1/practice/mark', {});
  ask(field, 'POST', '/api/v1/practice/stop', {});
  expect(ask(field, 'GET', '/api/v1/practice/runs').runs.length).toBeGreaterThan(before);
});

test('all names are made up', () => {
  const recorded = readFileSync(join(__dirname, '..', 'demo', 'recorded.json'), 'utf8');
  expect(recorded).not.toMatch(/david|masin|5987|galaxia-fms-|Bearer|"token(_hash|Hash)?":"[^"]/i);
  // Teams 9990 and up are the ones that events use for tests.
  expect(demoTeam).toBeGreaterThan(9990);
});

test('no route is there twice', () => {
  const seen = routes.flat().map(({ method, path }) => `${method} ${path}`);
  expect(new Set(seen).size).toBe(seen.length);
});

test('a result that is opened to correct it still adds up', () => {
  const field = new DemoField();
  for (const { id, result } of ask(field, 'GET', '/api/v1/matches?type=qualification').matches) {
    if (result !== null) {
      const { state } = ask(field, 'GET', `/api/v1/matches/${id}`);
      const { alliances } = ask(field, 'POST', `/match_review/${id}/summary`, state);
      expect(Object.fromEntries(alliances.map((one: any) => [one.id, Number(one.score)]))).toEqual(result.scores);
    }
  }
});
