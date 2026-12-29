// What the demo field answers, route by route. A route that is not here answers as a Galaxia that does not have it (404),
// and a button whose route is not here says that the demo only shows it. To add a screen's answers, put a list of
// DemoRoute in a file of your own beside this one, and name it in `routes`.

import type { SavedField } from '@/store/storage';
import { demoWords } from '@/strings/app-first';
import { alertsRoutes } from './alerts';
import { appRobotRoutes } from './app-robot';
import { DemoField, demoId, demoTeam, Refusal } from './field';
import { demoFilms } from './recordings';
import type { DemoRobot } from './robot';

export { DemoField, demoId, demoTeam, Refusal };
export type { DemoRobot };

export interface DemoAsk {
  // The groups of the route's path.
  params: string[];
  query: Record<string, string[]>;
  // As the screen sent it.
  body: any; // eslint-disable-line @typescript-eslint/no-explicit-any
  now: number;
  robot: DemoRobot;
  field: DemoField;
}
// path is matched without the query. Throw a Refusal to answer as a field that will not.
export interface DemoRoute { method: string; path: RegExp; answer: (ask: DemoAsk) => unknown }

export const demoSaved: SavedField = { id: demoId, name: demoWords.field, host: demoWords.mark.toLowerCase(), usedAt: 0, role: 'admin' };

const get = (path: RegExp, answer: DemoRoute['answer']): DemoRoute => ({ method: 'GET', path, answer });
const post = (path: RegExp, answer: DemoRoute['answer']): DemoRoute => ({ method: 'POST', path, answer });

// The first matches again as practice matches, so that no list of the app opens empty.
const practiceIds = 100;
function matchesOf(field: DemoField, type: string | undefined) {
  const { matches } = field.recorded;
  return type === 'qualification' ? matches : type !== 'practice' ? [] : matches.slice(0, 3).map((match, index) => ({
    ...match, id: practiceIds + index, type: 'Practice', shortName: `P${index + 1}`, longName: `Practice ${index + 1}`,
  }));
}

// What was counted to give a score, and back: a ball is two points in the autonomous period and one after it.
const parkedIn = (score: number) => (score % 3 === 0 ? 1 : 0);

function countedFor(score: number) {
  const balls = score - 3 * parkedIn(score);
  const auto = Math.floor(balls / 4);
  return {
    elements: { balls: { counts: { auto, teleop: balls - 2 * auto } } },
    robots: [parkedIn(score) ? { park: { bool: true, phase: 'teleop' } } : {}, {}, {}], fouls: [], cards: {}, disqualified: false,
  };
}

type Counted = Partial<ReturnType<typeof countedFor>> | undefined;

function pointsOf(own: Counted, other: Counted): number {
  const { auto = 0, teleop = 0 } = own?.elements?.balls?.counts ?? {};
  const parked = (own?.robots ?? []).filter((robot) => (robot as { park?: { bool?: boolean } } | null)?.park?.bool).length;
  return 2 * auto + teleop + 3 * parked + 3 * (other?.fouls ?? []).length;
}

// The battery and the link of a robot through a match or a run, as the FMS's log has it.
function logOf(match: string, team: number, station: string, start: string, seconds: number, low: number) {
  const time = Array.from({ length: Math.max(2, Math.floor(seconds * 2)) }, (_, index) => index / 2);
  const away = (at: number) => team === 9994 && at > 60 && at < 63;
  const battery = time.map((at) => (away(at) ? null : Math.round((12.7 - 0.004 * at - (12.4 - low) * Math.abs(Math.sin(at / 2.9))) * 100) / 100));
  const volts = battery.filter((value) => value !== null);
  const dropped = time.some(away);
  return {
    match, matchType: 'Qualification', team, station, start,
    samples: {
      time, connected: time.map((at) => !away(at)), enabled: time.map((at) => at < 15 || at > 17), battery, tripMs: time.map((at) => (away(at) ? null : 6 + (at % 5))),
      lost: time.map((at) => (away(at) ? 20 : 0)),
    },
    report: {
      verdict: dropped ? 'watch' : 'good', findings: dropped ? ['the robot was away for 3 seconds'] : [], lostPackets: dropped ? 120 : 2,
      lossPercent: dropped ? 2.1 : 0, robotDownSec: dropped ? 3 : 0, tripTimeMs: { max: 11 }, batteryVolts: { min: Math.min(...volts), count: volts.length },
    },
  };
}

function logs(field: DemoField) {
  const played = field.recorded.matches.filter(({ startedAt }) => startedAt !== null);
  return [
    ...played.flatMap((match) => Object.entries(match.teams).flatMap(([alliance, teams]) => teams.map((team, index) => (
      logOf(match.longName, team, `${alliance[0].toUpperCase()}${index + 1}`, match.startedAt!, 137, 10.4 + index / 10)
    )))),
    ...field.practiceRuns().flatMap((run) => Object.entries(run.teams).map(([station, team]) => (
      logOf('Practice', team, station, run.startedAt, run.seconds, run.minBattery || 10.8)
    ))),
  ];
}

function deviceOf(field: DemoField, id: string) {
  const device = field.recorded.devices.devices.find((one) => one.id === id);
  if (device === undefined) {
    throw new Refusal(404, 'there is no such device');
  }
  return device;
}

// The values of the robot by name, some of them as it drives.
function valueOf(name: string, robot: DemoRobot): number | boolean | undefined {
  const round = (value: number) => Math.round(value * 1000) / 1000;
  switch (name) {
    case '/Robot/Arm/Angle': return round(robot.arm);
    case '/Robot/Arm/Goal': return robot.armGoal;
    case '/Robot/Arm/AtGoal': return Math.abs(robot.arm - robot.armGoal) < 3;
    case '/Robot/Arm/MotorTemp': return round(robot.motorTemp);
    case '/Robot/Arm/Volts': return round((robot.enabled ? robot.armGoal - robot.arm : 0) * 0.09);
    case '/Robot/Drive/Pose#x': return round(robot.x);
    case '/Robot/Drive/Pose#y': return round(robot.y);
    case '/Robot/Drive/Pose#degrees': return round(robot.heading);
    case '/Robot/Drive/Speed': return round(robot.speed);
    case '/Robot/SystemStats/BatteryVoltage': return round(robot.battery);
    case '/FMSInfo/FMSControlWord': return robot.mode === 'auto' ? 35 : robot.mode === 'teleop' ? 33 : 32;
  }
  const wheel = /^\/Robot\/Drive\/ModuleCurrents#(\d)$/.exec(name);
  return wheel === null ? undefined : round(robot.speed * (5 + Number(wheel[1]) / 2));
}

function values(field: DemoField, ask: DemoAsk, from: DemoRobot) {
  const words = (ask.query.search?.[0] ?? '').toLowerCase().split(/\s+/).filter(Boolean);
  const found = field.recorded.robotValues
    .filter(({ name }) => words.every((word) => name.toLowerCase().includes(word)))
    .map((one) => ({ ...one, value: one.name === '/Robot/Console' ? '' : valueOf(one.name, from) ?? one.value, age: 0.1 }));
  return { total: found.length, values: found.slice(0, Number(ask.query.limit?.[0] ?? 100)) };
}

const series = (names: string[] | undefined, times: number[], robotAt: (time: number) => DemoRobot, field: DemoField) => ({
  series: (names ?? []).map((name) => {
    const known = field.recorded.robotValues.find((one) => one.name === name);
    return { name, kind: known?.kind ?? 'number', unit: known?.unit ?? '', times, values: times.map((time) => valueOf(name, robotAt(time)) ?? (typeof known?.value === 'number' ? known.value : null)) };
  }),
});

const steps = (from: number, to: number, count: number) => Array.from({ length: count + 1 }, (_, index) => Math.round((from + (to - from) * index / count) * 100) / 100);

const lastMinutes = (field: DemoField, text: string) => field.now() - 1000 * Number(text);

const own: DemoRoute[] = [
  get(/^\/api\/v1\/field$/, () => ({ id: demoId, name: demoWords.field, hasAccounts: true, canSetUp: false, canRequest: false, signInRequired: true })),
  get(/^\/api\/v1\/auth$/, ({ field }) => field.recorded.auth),
  get(/^\/api\/v1\/field-use$/, () => ({ use: 'practice', chosen: true })),
  post(/^\/api\/v1\/auth\/web-session$/, () => { throw new Refusal(409, demoWords.noPage); }),
  // Never "stopped", whatever is pressed: nobody may learn to trust this.
  post(/^\/api\/v1\/stop$/, () => { throw new Refusal(409, demoWords.noStop); }),

  post(/^\/api\/v1\/match\/(\w+)$/, ({ field, params, body }) => field.match(params[0], body?.data)),
  get(/^\/api\/v1\/practice$/, ({ field }) => field.practice()),
  get(/^\/api\/v1\/practice\/runs$/, ({ field }) => ({ runs: field.practiceRuns() })),
  { method: 'PATCH', path: /^\/api\/v1\/practice\/runs\/(\d+)$/, answer: ({ field, params, body }) => field.changeRun(Number(params[0]), body) },
  { method: 'DELETE', path: /^\/api\/v1\/practice\/runs\/(\d+)$/, answer: ({ field, params }) => field.changeRun(Number(params[0]), null) },
  post(/^\/api\/v1\/practice\/mark$/, ({ field }) => field.mark(true)),
  { method: 'DELETE', path: /^\/api\/v1\/practice\/mark$/, answer: ({ field }) => field.mark(false) },
  post(/^\/api\/v1\/practice\/(setup|next|start|stop)$/, ({ field, params, body }) => field.practise(params[0], body)),

  get(/^\/api\/v1\/matches$/, ({ field, query }) => ({ matches: matchesOf(field, query.type?.[0]) })),
  get(/^\/api\/v1\/matches\/(\d+)$/, ({ field, params }) => {
    const match = ['qualification', 'practice'].flatMap((type) => matchesOf(field, type)).find(({ id }) => id === Number(params[0]));
    if (match === undefined) {
      throw new Refusal(404, 'there is no such match');
    }
    const { result } = match;
    const computed = result && {
      ...field.recorded.matchDetail.computed,
      alliances: Object.fromEntries(['red', 'blue'].map((id) => {
        const score = result.scores[id as 'red' | 'blue'] ?? 0;
        const rp = result.winner === id ? 2 : result.winner === '' ? 1 : 0;
        const parked = 3 * parkedIn(score);
        return [id, {
          score, rp: { win: rp }, rpTotal: rp,
          breakdown: [{ id: 'ball_points', name: 'Balls', value: score - parked }, { id: 'park_points', name: 'Parked', value: parked }, { id: 'foul_points', name: 'Fouls', value: 0 }],
        }];
      })),
    };
    const state = result && {
      alliances: Object.fromEntries((['red', 'blue'] as const).map((id) => [id, countedFor(result.scores[id] ?? 0)])), field: {},
    };
    return { match, computed, changes: [], state };
  }),
  post(/^\/match_review\/(\d+)\/summary$/, ({ body }) => {
    const { red, blue } = (body?.alliances ?? {}) as Record<string, Counted>;
    return { alliances: [{ id: 'red', score: String(pointsOf(red, blue)) }, { id: 'blue', score: String(pointsOf(blue, red)) }], errors: null };
  }),
  get(/^\/api\/v1\/teams$/, ({ field }) => field.recorded.teams),
  post(/^\/api\/v1\/teams$/, () => undefined),
  get(/^\/api\/v1\/rankings$/, ({ field }) => field.recorded.rankings),
  get(/^\/api\/v1\/alliances$/, () => ({ alliances: [] })),
  get(/^\/queue\/state$/, () => ({ Entries: [], MatchSize: 6, Matches: [] })),
  get(/^\/api\/v1\/match_logs$/, ({ field, query }) => ({
    brownoutRiskVolts: 7, logs: logs(field).filter(({ start }) => start >= (query.from?.[0] ?? '') && start <= (query.to?.[0] ?? '9')),
  })),
  get(/^\/api\/v1\/diagnostics\/connection\/(\d+)\/(\w+)$/, () => ({ plays: [] })),

  get(/^\/api\/v1\/devices$/, ({ field }) => field.recorded.devices),
  get(/^\/api\/v1\/devices\/([^/]+)$/, ({ field, params }) => ({ device: deviceOf(field, params[0]) })),
  get(/^\/setup\/devices\/state$/, ({ field }) => field.recorded.devicesState),
  post(/^\/setup\/devices\/([^/]+)\/identify$/, () => undefined),
  get(/^\/setup\/bindings\/state$/, ({ field }) => field.recorded.bindings),
  get(/^\/api\/v1\/automations$/, ({ field }) => field.recorded.automations),
  get(/^\/api\/v1\/automations\/log$/, ({ field }) => field.recorded.automationLog),
  post(/^\/api\/v1\/automations\/(pause|resume)$/, ({ field, params }) => {
    field.recorded.automations.paused = params[0] === 'pause';
  }),
  get(/^\/api\/v1\/cameras$/, ({ field }) => ({
    receivers: [{
      address: 'demo', computer: 'Camera computer', ...demoFilms(field), cameras: ['Red corner', 'Blue corner', 'Scoring table'].map((label, index) => ({
        name: `cam${index + 1}`, label, computer: 'Camera computer', live: index < 2, last_seen: new Date(lastMinutes(field, index < 2 ? '1' : '400')).toISOString(), width: 1280, height: 720,
        problem: index < 2 ? '' : 'the cable is loose, or the camera is off',
      })),
    }],
    total: 3, live: 2, recording: demoFilms(field).recording, problems: [],
  })),
  get(/^\/api\/v1\/field-app\/state$/, ({ field }) => field.recorded.fieldApp),
  get(/^\/api\/v1\/field-app\/health$/, ({ field }) => field.recorded.health),
  get(/^\/api\/v1\/field-app\/network$/, ({ field }) => field.recorded.network),
  get(/^\/api\/v1\/field-app\/timer$/, ({ field }) => ({
    ...field.recorded.timer, now: new Date(field.now()).toISOString(),
    state: { ...field.recorded.timer.state, running: field.timer.running, startedAt: new Date(field.timer.startedAt).toISOString(), paused: field.timer.paused },
  })),
  post(/^\/api\/v1\/field-app\/timer$/, ({ field, body }) => {
    const { timer } = field;
    const gone = timer.running ? (field.now() - timer.startedAt) / 1000 : timer.paused;
    field.timer = body.action === 'start' ? { running: true, startedAt: field.now() - gone * 1000, paused: gone }
      : body.action === 'pause' ? { running: false, startedAt: 0, paused: gone } : { running: false, startedAt: 0, paused: 0 };
  }),

  get(/^\/api\/v1\/accounts$/, ({ field }) => field.recorded.accounts),
  get(/^\/api\/v1\/roles$/, ({ field }) => field.recorded.roles),
  get(/^\/api\/v1\/invites$/, ({ field }) => field.recorded.invites),
  get(/^\/api\/v1\/auth\/devices$/, ({ field }) => field.recorded.authDevices),
  get(/^\/api\/v1\/auth\/sessions$/, ({ field }) => field.recorded.sessions),
  get(/^\/api\/v1\/audit$/, ({ field, query }) => (query.before ? { entries: [] } : field.recorded.audit)),
  get(/^\/api\/v1\/access$/, ({ field }) => field.recorded.access),

  get(/^\/api\/v1\/robot$/, ({ field, robot }) => ({
    ...field.robotNow(), limits: [],
    console: [{ time: '', text: 'Robot code of the demo is running' }, ...(robot.enabled ? [{ time: '', text: `Mode: ${robot.mode}` }] : [])],
  })),
  get(/^\/api\/v1\/robot\/values$/, (ask) => values(ask.field, ask, ask.robot)),
  get(/^\/api\/v1\/robot\/history$/, ({ field, query, now }) => (
    series(query.name, steps(-Number(query.seconds?.[0] ?? 30), 0, 150), (time) => field.robotAt(now + time * 1000), field)
  )),
  post(/^\/api\/v1\/robot\/marks$/, ({ field, body }) => field.markRobot(body?.text ?? '')),
  post(/^\/api\/v1\/robot\/holder$/, ({ field, body, now }) => {
    field.holder = body.name ? { name: body.name, note: body.note ?? '', since: new Date(now).toISOString() } : null;
  }),
  get(/^\/api\/v1\/robot\/recordings$/, ({ field, query }) => ({ recordings: field.recordings().filter(({ starred }) => !query.starred || starred) })),
  get(/^\/api\/v1\/robot\/recordings\/([^/]+)$/, ({ field, params }) => field.recording(field.recordedRun(params[0]))),
  { method: 'PATCH', path: /^\/api\/v1\/robot\/recordings\/([^/]+)$/, answer: ({ field, params, body }) => {
    const run = field.recordedRun(params[0]);
    run.recording = { ...run.recording, ...body };
    return field.recording(run);
  } },
  get(/^\/api\/v1\/robot\/recordings\/([^/]+)\/values$/, (ask) => {
    const run = ask.field.recordedRun(ask.params[0]);
    const { seconds } = ask.field.recording(run);
    const robots = steps(0, seconds, 60).map((time) => ask.field.robotAt(run.startsAt + time * 1000 - 1));
    const all = values(ask.field, { ...ask, query: { ...ask.query, limit: ['1000'] } }, robots[robots.length - 1]);
    return {
      values: all.values.map(({ name, kind, unit, value }) => {
        const seen = robots.map((robot) => valueOf(name, robot)).filter((one) => typeof one === 'number');
        return { name, kind, unit, last: value, ...(seen.length > 0 && { min: Math.min(...seen), max: Math.max(...seen) }) };
      }),
    };
  }),
  get(/^\/api\/v1\/robot\/recordings\/([^/]+)\/series$/, ({ field, params, query }) => {
    const run = field.recordedRun(params[0]);
    return series(query.name, steps(0, field.recording(run).seconds, 240), (time) => field.robotAt(run.startsAt + time * 1000), field);
  }),
  get(/^\/api\/v1\/computers$/, ({ field }) => ({ ...field.recorded.computers, waiting: field.computersWaiting ? field.recorded.computers.waiting : [] })),
  post(/^\/api\/v1\/computers\/([^/]+)$/, ({ field }) => {
    field.computersWaiting = false;
    field.tell();
  }),
  get(/^\/api\/v1\/bench$/, ({ field }) => field.recorded.bench),
];

export const routes: DemoRoute[][] = [own, appRobotRoutes, alertsRoutes];

const decoded = (text: string) => decodeURIComponent(text.replace(/\+/g, ' '));

// One request to the demo field: what a Galaxia would answer, as a copy, or a Refusal.
export function askDemo(field: DemoField, method: string, address: string, body?: unknown): unknown {
  const [path, search = ''] = address.split('?');
  const query: Record<string, string[]> = {};
  for (const pair of search.split('&').filter(Boolean)) {
    const [key, value = ''] = pair.split('=');
    (query[decoded(key)] ??= []).push(decoded(value));
  }
  for (const route of routes.flat()) {
    const found = route.method === method ? route.path.exec(path) : null;
    if (found !== null) {
      const answer = route.answer({ params: found.slice(1).map(decoded), query, body, now: field.now(), robot: field.robot, field });
      return answer === undefined ? undefined : JSON.parse(JSON.stringify(answer));
    }
  }
  throw method === 'GET' ? new Refusal(404, 'the demo does not have this') : new Refusal(409, demoWords.notHere);
}
