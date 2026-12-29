// A field that is made up, on the phone and nowhere else. It keeps a clock, a match and a robot that drives, and says
// what a Galaxia would say about them. What does not change is in recorded.json: answers of a real Galaxia 1.3.0 with a
// simulated field, with made-up names. Nothing here can reach a network.

import { demoNotices } from './alerts';
import type {
  ApiMatch, ArenaStatus, GameView, LiveMessages, PracticeRun, PracticeState, RawValue, RealtimeScore, Recording, ScoreChange, Station,
} from '@/api/types';
import { demoWords } from '@/strings/app-first';
import recordedJson from './recorded.json';
import { ballsAfter, type DemoRobot, robotAt, scoredAt } from './robot';

export const demoId = 'demo';
export const demoTeam = 9991;

// What a Galaxia says when it does not do something. The client makes the app's own error of it.
export class Refusal extends Error {
  constructor(readonly status: number, message: string) {
    super(message);
  }
}

// Everything in recorded.json happened a few minutes before this.
const recordedAt = Date.parse('2026-12-29T16:21:00Z');
const time = /^(202\d-\d\d-\d\dT\d\d:\d\d:\d\d)(\.\d+)?Z$/;

// Moves all times, so that they were a few minutes ago now.
function moved<T>(value: T, by: number): T {
  if (typeof value === 'string') {
    const found = time.exec(value);
    return found === null ? value : new Date(Date.parse(`${found[1]}Z`) + by).toISOString() as T;
  }
  if (Array.isArray(value)) {
    return value.map((one) => moved(one, by)) as T;
  }
  if (value !== null && typeof value === 'object') {
    return Object.fromEntries(Object.entries(value).map(([key, one]) => [key, moved(one, by)])) as T;
  }
  return value;
}

export type Recorded = typeof recordedJson;

const countdownMs = 3000;

// One time that the robots are enabled, from second to second of the match.
interface Run {
  id: number;
  // After the countdown.
  startsAt: number;
  // When it ended, or null while it goes on.
  endedAt: number | null;
  stopped: boolean;
  firstSec: number;
  lastSec: number;
  part: string;
  practice: boolean;
  driver: string;
  teams: Record<string, number>;
  marks: number[];
  note: string;
  score: Record<string, number>;
  // What the programmers wrote about its recording.
  recording: Partial<Pick<Recording, 'title' | 'note' | 'result' | 'starred'>>;
  robotMarks: { at: number; text: string; by: string }[];
}

interface Loaded { id: number; longName: string; practice: boolean; teams: Record<string, number>; bypassed: Set<string> }

type Send = (type: string, data?: unknown) => void;

const lineUp = (match: ApiMatch): Record<string, number> => Object.fromEntries(
  Object.entries(match.teams).flatMap(([alliance, teams]) => teams.map((team, index) => [`${alliance[0].toUpperCase()}${index + 1}`, team])),
);

const tenth = (seconds: number) => Math.round(seconds * 10) / 10;

export class DemoField {
  readonly recorded: Recorded;
  readonly game: GameView;
  private runs: Run[] = [];
  private loaded: Loaded;
  // The match is over and waits for somebody to post or discard it.
  private finished = false;
  private drivers = ['Ada', 'Max'];
  private driver = 'Ada';
  private part = 'driving';
  private freeMinutes = 5;
  private teams: Record<string, number> = { R1: demoTeam };
  private counts: Record<string, Record<string, number>> = {};
  private parked: Record<string, boolean[]> = {};
  private fouls: Record<string, { id: number; type: string; robot?: number }[]> = {};
  private cards: Record<string, Record<string, string>> = {};
  private changes: { change: ScoreChange; before: () => void; undone: boolean }[] = [];
  private seq = 0;
  private given = 0; // How many balls of the robot are counted already.
  holder: { name: string; note: string; since: string } | null = null;
  private displays = { audienceDisplayMode: 'score', allianceStationDisplayMode: 'match' };
  computersWaiting: boolean;
  timer = { running: false, startedAt: 0, paused: 0 };
  private listeners = new Set<(field: DemoField) => void>();
  private ticking: ReturnType<typeof setInterval> | null = null;

  constructor(readonly now: () => number = Date.now) {
    const start = now();
    this.recorded = moved(recordedJson, start - recordedAt);
    this.game = this.recorded.game as unknown as GameView;
    this.computersWaiting = this.recorded.computers.waiting.length > 0;
    this.loaded = { id: 0, longName: 'Practice', practice: true, teams: this.teams, bypassed: new Set() };
    this.clearScore();
    // An evening so far, and a run that is under way as somebody looks in.
    const minute = 60000;
    this.runs = [
      this.pastRun(1, start - 52 * minute, 'Max', 'driving', 120, ''),
      this.pastRun(2, start - 46 * minute, 'Ada', 'driving', 120, 'New wheels'),
      this.pastRun(3, start - 31 * minute, 'Ada', 'auto', 15, ''),
      this.pastRun(4, start - 24 * minute, 'Max', 'driving', 74, 'A ball got stuck'),
      this.pastRun(5, start - 11 * minute, 'Max', 'match', 137, ''),
    ];
    this.runs[1].recording = { title: 'New wheels', result: 'good', starred: true, note: 'Much better in the corners.' };
    this.runs[3].recording = { result: 'bad' };
    this.begin(true, start - 34000);
    this.advance();
  }

  // The parts that can be practised, by where they are in the match.
  private span(part: string): { firstSec: number; lastSec: number } {
    const { phases } = this.game;
    const [auto, driving] = [phases[0], phases[phases.length - 1]];
    const whole = driving.start + driving.duration;
    switch (part) {
      case 'match':
        return { firstSec: 0, lastSec: whole };
      case 'auto':
        return { firstSec: 0, lastSec: auto.duration };
      case 'free':
        return { firstSec: driving.start, lastSec: driving.start + this.freeMinutes * 60 };
      default:
        return { firstSec: driving.start, lastSec: whole };
    }
  }

  private pastRun(id: number, startsAt: number, driver: string, part: string, seconds: number, note: string): Run {
    const span = this.span(part);
    const run: Run = {
      id, startsAt, endedAt: startsAt + seconds * 1000, stopped: seconds < span.lastSec - span.firstSec, ...span, part, practice: true,
      driver, teams: { R1: demoTeam }, marks: scoredAt(seconds), note, score: { red: 0, blue: 0 }, recording: {}, robotMarks: [],
    };
    run.score.red = ballsAfter(seconds) + (part === 'auto' ? ballsAfter(seconds) : 0);
    return run;
  }

  // What happens now

  private get current(): Run | null {
    const last = this.runs[this.runs.length - 1];
    return last !== undefined && last.endedAt === null ? last : null;
  }

  private begin(practice: boolean, startsAt: number): void {
    this.clearScore();
    this.finished = false;
    const span = practice ? this.span(this.part) : this.span('match');
    this.runs.push({
      id: Math.max(0, ...this.runs.map(({ id }) => id)) + 1, startsAt, endedAt: null, stopped: false, ...span, part: practice ? this.part : 'match',
      practice, driver: practice ? this.driver : '', teams: this.loaded.teams, marks: [], note: '', score: { red: 0, blue: 0 }, recording: {}, robotMarks: [],
    });
  }

  private end(at: number, stopped: boolean): void {
    const run = this.current;
    if (run !== null) {
      this.count(run, at);
      run.endedAt = at;
      run.stopped = stopped;
      run.score = this.scores();
      this.finished = true;
    }
  }

  // Lets happen what has happened since the last time somebody asked.
  private advance(): void {
    const run = this.current;
    if (run === null) {
      return;
    }
    const end = run.startsAt + (run.lastSec - run.firstSec) * 1000;
    this.count(run, Math.min(this.now(), end));
    if (this.now() >= end) {
      this.end(end, false);
    }
  }

  private count(run: Run, at: number): void {
    if (!this.robotDrives(run)) {
      return;
    }
    const balls = ballsAfter(this.drivenIn(run, at));
    if (balls > this.given) {
      const phase = this.phaseAt(run, at)?.robots === 'auto' ? 'auto' : 'teleop';
      this.change({ alliance: 'red', robot: 0, element: 'balls', op: 'increment', value: balls - this.given, bucket: phase }, 'device');
      this.given = balls;
    }
  }

  private robotDrives = (run: Run) => Object.values(run.teams).includes(demoTeam);

  private phaseAt(run: Run, at: number) {
    const second = run.firstSec + (at - run.startsAt) / 1000;
    const { phases } = this.game;
    return phases.find((phase) => second >= phase.start && second < phase.start + phase.duration) ?? phases[phases.length - 1];
  }

  // Seconds the robot was enabled in the run up to that moment.
  private drivenIn(run: Run, at: number): number {
    const until = run.firstSec + (Math.min(at, run.endedAt ?? at) - run.startsAt) / 1000;
    return this.game.phases.reduce((sum, phase) => {
      const end = phase === this.game.phases[this.game.phases.length - 1] ? Infinity : phase.start + phase.duration;
      const from = Math.max(run.firstSec, phase.start);
      return phase.robots === 'disabled' ? sum : sum + Math.max(0, Math.min(until, end) - from);
    }, 0);
  }

  // The robot at any moment of the evening.
  robotAt(at: number): DemoRobot {
    const run = [...this.runs].reverse().find((one) => one.startsAt <= at && this.robotDrives(one));
    if (run === undefined) {
      return robotAt(0, '', at / 1000);
    }
    const over = run.endedAt !== null && at >= run.endedAt;
    const robots = over ? 'disabled' : this.phaseAt(run, at).robots;
    return robotAt(this.drivenIn(run, at), robots === 'auto' ? 'auto' : robots === 'disabled' ? '' : 'teleop', at / 1000);
  }

  get robot(): DemoRobot {
    return this.robotAt(this.now());
  }

  private get state(): 'pre' | 'countdown' | 'running' | 'post' {
    const run = this.current;
    return run === null ? (this.finished ? 'post' : 'pre') : this.now() < run.startsAt ? 'countdown' : 'running';
  }

  private onlyIn(states: string[], words: string): void {
    if (!states.includes(this.state)) {
      throw new Refusal(409, words);
    }
  }

  // The score

  private clearScore(): void {
    this.given = 0;
    this.changes = [];
    this.counts = { red: { auto: 0, teleop: 0 }, blue: { auto: 0, teleop: 0 } };
    this.parked = { red: [false, false, false], blue: [false, false, false] };
    this.fouls = { red: [], blue: [] };
    this.cards = { red: {}, blue: {} };
  }

  private allianceScore(id: string): { score: number; foulPoints: number; balls: number; park: number } {
    const other = id === 'red' ? 'blue' : 'red';
    const balls = 2 * this.counts[id].auto + this.counts[id].teleop;
    const park = 3 * this.parked[id].filter(Boolean).length;
    const foulPoints = 3 * this.fouls[other].length;
    return { score: balls + park + foulPoints, foulPoints, balls, park };
  }

  private scores = () => ({ red: this.allianceScore('red').score, blue: this.allianceScore('blue').score });

  private change(command: { alliance: string; robot: number; element: string; op: string; value?: unknown; bucket?: string }, kind: string): void {
    const { alliance, robot, element, op } = command;
    const counts = this.counts[alliance];
    const parked = this.parked[alliance];
    if (counts === undefined) {
      throw new Refusal(400, demoWords.notHere);
    }
    const run = this.current;
    const bucket = command.bucket ?? (run !== null && this.phaseAt(run, this.now()).robots === 'auto' ? 'auto' : 'teleop');
    let before: () => void;
    if (element === 'balls') {
      const was = counts[bucket] ?? 0;
      const step = typeof command.value === 'number' ? command.value : 1;
      const now = op === 'set' ? Number(command.value) : was + (op === 'decrement' ? -step : step);
      const by = Math.max(0, now) - was;
      counts[bucket] = was + by;
      before = () => {
        counts[bucket] = Math.max(0, counts[bucket] - by);
      };
    } else {
      const was = parked[robot - 1];
      parked[robot - 1] = command.value === true;
      before = () => {
        parked[robot - 1] = was;
      };
    }
    this.changes.push({
      change: { seq: ++this.seq, alliance, robot, element, op, value: command.value, bucket, phase: bucket, source: { kind, name: kind === 'device' ? 'Goal counter, red' : 'You' } },
      before, undone: false,
    });
  }

  // A scoring or referee panel. It gets what a panel of the FMS gets, over a connection of its own.
  panel(send: Send): { receive: (type: string, data: unknown) => void; close: () => void } {
    let sent = 0;
    let runs = this.runs.length;
    const update = () => {
      if (runs !== this.runs.length) {
        runs = this.runs.length;
        send('resetLocalState');
      }
      for (const { change, undone } of this.changes) {
        if (change.seq > sent) {
          sent = change.seq;
          send('scoreChange', { change, undone });
        }
      }
    };
    const open = () => this.onlyIn(['running', 'post'], 'there is no match to score');
    const receive = (type: string, data: unknown) => {
      try {
        this.advance();
        switch (type) {
          case 'score':
            open();
            this.change(data as Parameters<DemoField['change']>[0], 'panel');
            break;
          case 'undo': {
            const entry = this.changes.find(({ change }) => change.seq === (data as { seq: number }).seq);
            if (entry !== undefined && !entry.undone) {
              entry.before();
              entry.undone = true;
              send('scoreChange', { change: entry.change, undone: true });
            }
            break;
          }
          case 'foul': {
            open();
            const foul = data as { alliance: string; type?: string; robot?: number; id?: number; remove?: number };
            const list = this.fouls[foul.alliance];
            this.fouls[foul.alliance] = foul.remove !== undefined ? list.filter(({ id }) => id !== foul.remove)
              : foul.id !== undefined ? list.map((one) => (one.id === foul.id ? { ...one, ...foul, id: one.id } : one))
                : [...list, { id: ++this.seq, type: foul.type ?? 'foul', ...(foul.robot && { robot: foul.robot }) }];
            break;
          }
          case 'card': {
            const card = data as { alliance: string; robot: number; card: string };
            this.cards[card.alliance] = { ...this.cards[card.alliance], [card.robot]: card.card };
            break;
          }
          case 'toggleBypass':
            this.match('bypass', data);
            break;
          case 'commitAndPost':
            this.match('commit');
            break;
          default: // Marking a moment, signals, and that somebody is done.
        }
        this.tell();
      } catch (error) {
        send('error', (error as Error).message);
      }
    };
    send('resetLocalState');
    update();
    const forget = this.listen(update);
    return { receive, close: forget };
  }

  // What can be asked of it

  match(command: string, data?: unknown): { state: string; matchId: number } {
    this.advance();
    switch (command) {
      case 'start':
        this.onlyIn(['pre'], 'a match is still in progress or has results pending');
        this.begin(this.loaded.practice, this.now() + countdownMs);
        break;
      case 'abort':
        this.onlyIn(['countdown', 'running'], 'no match is running');
        this.stopRun();
        break;
      case 'commit':
      case 'commit_again':
      case 'discard': {
        this.onlyIn(['post'], 'there is no result');
        const played = this.recorded.matches.find(({ id }) => id === this.loaded.id) as ApiMatch | undefined;
        if (played !== undefined && command === 'commit') {
          const scores = this.scores();
          Object.assign(played, {
            status: 'complete', startedAt: new Date(this.runs[this.runs.length - 1].startsAt).toISOString(),
            result: { winner: scores.red === scores.blue ? '' : scores.red > scores.blue ? 'red' : 'blue', tiebreak: '', scores },
          });
          this.load(null);
        }
        this.finished = false;
        this.clearScore();
        break;
      }
      case 'load':
        this.onlyIn(['pre'], 'a match is still in progress or has results pending');
        this.load(Number((data as { MatchId?: number } | undefined)?.MatchId ?? 0));
        break;
      case 'teams': {
        this.onlyIn(['pre'], 'the teams can only be changed before the match');
        const teams = Object.entries(data as Record<string, number>).map(([place, team]) => [`${place[0]}${place.slice(-1)}`, Number(team)]);
        this.loaded.teams = { ...this.loaded.teams, ...Object.fromEntries(teams) };
        break;
      }
      case 'bypass': {
        const station = String(data);
        if (!this.loaded.bypassed.delete(station)) {
          this.loaded.bypassed.add(station);
        }
        break;
      }
      case 'audience_display':
        this.displays.audienceDisplayMode = String(data);
        break;
      case 'station_display':
        this.displays.allianceStationDisplayMode = String(data);
        break;
      case 'bypass_empty': // Empty stations are bypassed always.
      case 'same_teams':
      case 'signal_volunteers':
      case 'signal_reset':
      case 'clear_faults':
      case 'show_result':
      case 'test_name':
        break;
      default:
        throw new Refusal(409, demoWords.notHere);
    }
    this.tell();
    const names = { pre: 'pre_match', countdown: 'countdown', running: 'in_match', post: 'post_match' };
    return { state: names[this.state], matchId: this.loaded.id };
  }

  private stopRun(): void {
    const run = this.current;
    if (run !== null && this.now() < run.startsAt) { // Nothing has moved yet.
      this.runs.pop();
      this.finished = true;
    } else {
      this.end(this.now(), true);
    }
  }

  // The match with this number, 0 for a test match, or null for the practice.
  private load(id: number | null): void {
    const match = this.recorded.matches.find((one) => one.id === id) as ApiMatch | undefined;
    this.clearScore();
    this.finished = false;
    this.loaded = match !== undefined
      ? { id: match.id, longName: match.longName, practice: false, teams: lineUp(match), bypassed: new Set() }
      : { id: 0, longName: id === null ? 'Practice' : 'Test Match', practice: id === null, teams: id === null ? this.teams : {}, bypassed: new Set() };
  }

  practise(action: string, body: { teams?: Record<string, number>; part?: string; driver?: string; freeMinutes?: number } = {}): PracticeState {
    this.advance();
    switch (action) {
      case 'setup':
        if (this.current !== null) {
          throw new Refusal(409, 'a run is going on');
        }
        this.teams = body.teams ? Object.fromEntries(Object.entries(body.teams).filter(([, team]) => team > 0)) : this.teams;
        this.part = body.part ?? this.part;
        this.freeMinutes = body.freeMinutes ?? this.freeMinutes;
        if (body.driver !== undefined) {
          this.driver = body.driver;
          this.drivers = [body.driver, ...this.drivers.filter((name) => name !== body.driver)].filter(Boolean);
        }
        if (this.loaded.practice || this.loaded.id === 0) {
          this.load(null);
        }
        break;
      case 'next':
        this.onlyIn(['pre', 'post'], 'a match is still in progress');
        this.load(null);
        break;
      case 'start':
        if (!this.loaded.practice || this.current !== null) {
          throw new Refusal(409, 'no practice is on the field');
        }
        this.begin(true, this.now() + countdownMs);
        break;
      case 'stop':
        if (this.current === null) {
          throw new Refusal(409, 'no practice is on the field');
        }
        this.stopRun();
        break;
      default:
        throw new Refusal(404, demoWords.notHere);
    }
    this.tell();
    return this.practice();
  }

  // Somebody saw the robot score, or takes that back.
  mark(add: boolean): PracticeState {
    this.advance();
    const run = this.current;
    if (run === null || this.now() < run.startsAt) {
      throw new Refusal(409, 'no run is going on');
    }
    run.marks = add ? [...run.marks, tenth((this.now() - run.startsAt) / 1000)] : run.marks.slice(0, -1);
    this.tell();
    return this.practice();
  }

  // What it says

  private asRun(run: Run): PracticeRun {
    const seconds = tenth((run.endedAt! - run.startsAt) / 1000);
    return {
      id: run.id, startedAt: new Date(run.startsAt).toISOString(), driver: run.driver, teams: run.teams, part: run.part,
      partName: this.parts().find(({ id }) => id === run.part)?.name ?? '', seconds, plannedSeconds: run.lastSec - run.firstSec,
      stopped: run.stopped, score: run.score, minBattery: this.robotDrives(run) ? this.lowest(run) : 0, linkLostSec: 0, marks: run.marks, note: run.note,
    };
  }

  private lowest(run: Run): number {
    let low = 13;
    for (let at = run.startsAt; at < (run.endedAt ?? this.now()); at += 500) {
      low = Math.min(low, this.robotAt(at).battery);
    }
    return Math.round(low * 100) / 100;
  }

  practiceRuns(): PracticeRun[] {
    this.advance();
    return this.runs.filter((run) => run.practice && run.endedAt !== null).map((run) => this.asRun(run)).reverse();
  }

  changeRun(id: number, change: { driver?: string; note?: string } | null): PracticeRun | undefined {
    const run = this.runs.find((one) => one.id === id && one.endedAt !== null);
    if (run === undefined) {
      throw new Refusal(404, `there is no run ${id}`);
    }
    if (change === null) {
      this.runs = this.runs.filter((one) => one !== run);
      return undefined;
    }
    Object.assign(run, change);
    return this.asRun(run);
  }

  private parts(): PracticeState['parts'] {
    const long = (part: string) => {
      const { firstSec, lastSec } = this.span(part);
      return lastSec - firstSec;
    };
    return [
      { id: 'match', name: 'Whole match', seconds: long('match') }, { id: 'auto', name: 'Autonomous only', seconds: long('auto') },
      { id: 'driving', name: 'Driving only', seconds: long('driving') }, { id: 'free', name: 'Free driving', seconds: long('free') },
    ];
  }

  practice(): PracticeState {
    this.advance();
    const run = this.current;
    const { state } = this;
    const active = this.loaded.practice;
    const span = this.span(this.part);
    const whole = span.lastSec - span.firstSec;
    const second = run === null ? 0 : Math.max(0, (this.now() - run.startsAt) / 1000);
    const left = run === null ? whole : run.lastSec - run.firstSec - second;
    const names = { pre: 'ready', countdown: 'countdown', running: 'running', post: 'over' } as const;
    return {
      active, state: active ? names[state] : this.loaded.id === 0 && state === 'pre' ? 'idle' : 'busy', onField: this.loaded.longName,
      robotsHeld: true, teams: this.teams, part: this.part, driver: this.driver, freeMinutes: this.freeMinutes, maxFreeMinutes: 15,
      parts: this.parts(), waitingFor: [], phase: active && state === 'running' ? this.phaseAt(run!, this.now()).name : '',
      remainingSec: active && state === 'post' ? 0 : tenth(run === null ? whole : this.modeLeft(run)),
      runSec: active && state === 'post' ? 0 : tenth(left), elapsedSec: tenth(second), marks: active ? (run?.marks ?? []) : [], score: active ? this.scores() : {},
      drivers: this.drivers, lastRun: this.practiceRuns()[0] ?? null,
    };
  }

  // Until the robots change from one state to another, as the clocks of the FMS count.
  private modeLeft(run: Run): number {
    const second = Math.max(run.firstSec, run.firstSec + (this.now() - run.startsAt) / 1000);
    const phase = this.phaseAt(run, Math.max(this.now(), run.startsAt));
    const isLast = phase === this.game.phases[this.game.phases.length - 1];
    return (isLast ? run.lastSec : Math.min(run.lastSec, phase.start + phase.duration)) - second;
  }

  private matchTime(): LiveMessages['matchTime'] {
    const { state } = this;
    const run = this.current;
    const running = state === 'running';
    const phase = running ? this.phaseAt(run!, this.now()) : undefined;
    const left = run !== null ? this.modeLeft(run) : this.span(this.part).lastSec - this.span(this.part).firstSec;
    return {
      MatchState: { pre: 0, countdown: 1, running: 2, post: 3 }[state],
      MatchTimeSec: running ? Math.floor(run!.firstSec + (this.now() - run!.startsAt) / 1000) : 0,
      PhaseIndex: phase === undefined ? -1 : this.game.phases.indexOf(phase), PhaseId: phase?.id ?? '', TimeoutDurationSec: 0,
      ...(this.loaded.practice && state !== 'post' && { RemainingSec: Math.ceil(left) }),
    };
  }

  private team(id: number | undefined) {
    const known = this.recorded.teams.teams.find((team) => team.id === id);
    return id ? { Id: id, Name: '', Nickname: known?.nickname ?? '', YellowCard: false, HasConnected: true, FtaNotes: '' } : null;
  }

  private arenaStatus(): ArenaStatus {
    const { robot, state } = this;
    const recorded = this.recorded.arenaStatus as unknown as ArenaStatus;
    const running = state === 'running' && this.phaseAt(this.current!, this.now()).robots !== 'disabled';
    const stations = Object.fromEntries(this.game.stations.map((id, index): [string, Station] => {
      const team = this.loaded.teams[id] ?? 0;
      const own = team === demoTeam;
      return [id, {
        ...recorded.AllianceStations[id], Team: this.team(team), Bypass: team === 0 || this.loaded.bypassed.has(id), EStop: false, AStop: false,
        Ethernet: team > 0,
        DsConn: team === 0 ? null : {
          DsLinked: true, RadioLinked: true, RioLinked: true, RobotLinked: true, Enabled: running && !this.loaded.bypassed.has(id), WrongStation: '',
          BatteryVoltage: own ? robot.battery : 12.4 - 0.1 * index, DsRobotTripTimeMs: 6 + index, MissedPacketCount: own ? 1 : index,
        },
        WifiStatus: { RadioLinked: team > 0, MBits: team > 0 ? 3.2 : 0, SignalNoiseRatio: team > 0 ? 41 : 0, ConnectionQuality: team > 0 ? 3 : 0 },
      }];
    }));
    return {
      ...recorded, MatchId: this.loaded.id, AllianceStations: stations, MatchState: { pre: 0, countdown: 1, running: 2, post: 3 }[state],
      CanStartMatch: state === 'pre', StartMatchConditions: state === 'pre' ? [] : ['a match is still in progress or has results pending'],
      StationChecks: Object.fromEntries(this.game.stations.map((id) => [id, { Light: (this.loaded.teams[id] ?? 0) > 0 ? 'green' : 'off', Items: [] }])),
      DriverStationsInControl: false,
    };
  }

  private matchLoad(): LiveMessages['matchLoad'] {
    const recorded = this.recorded.matchLoad as unknown as LiveMessages['matchLoad'];
    const teams = this.loaded.teams;
    const places = { Red1: teams.R1, Red2: teams.R2, Red3: teams.R3, Blue1: teams.B1, Blue2: teams.B2, Blue3: teams.B3 };
    return {
      ...recorded, AllowSubstitution: true,
      Match: {
        ...recorded.Match, Id: this.loaded.id, Type: this.loaded.id === 0 ? 0 : 2, LongName: this.loaded.longName, ShortName: this.loaded.id === 0 ? 'T' : `Q${this.loaded.id}`,
        ...Object.fromEntries(Object.entries(places).map(([place, team]) => [place, team ?? 0])),
      },
      Teams: Object.fromEntries(this.game.stations.map((id) => [id, this.team(teams[id])])),
    };
  }

  private realtimeScore(): RealtimeScore {
    const recorded = this.recorded.realtimeScore as unknown as RealtimeScore;
    const { red, blue } = this.scores();
    const winner = red === blue ? '' : red > blue ? 'red' : 'blue';
    const alliances = Object.fromEntries(['red', 'blue'].map((id) => {
      const { score, foulPoints, balls, park } = this.allianceScore(id);
      const counts = Object.fromEntries(Object.entries(this.counts[id]).filter(([, count]) => count > 0));
      const rp = winner === id ? 2 : winner === '' ? 1 : 0;
      return [id, {
        ...recorded.alliances[id], score, foulPoints, rp: { win: rp }, rpTotal: rp,
        breakdown: [{ id: 'ball_points', name: 'Balls', value: balls }, { id: 'park_points', name: 'Parked', value: park }, { id: 'foul_points', name: 'Fouls', value: foulPoints }],
        state: {
          elements: { balls: { counts } as RawValue }, robots: this.parked[id].map((bool) => ({ park: { bool } })), fouls: this.fouls[id], cards: this.cards[id],
        },
      }];
    }));
    return { ...recorded, gameHash: this.game.hash, seq: this.seq, winner, alliances };
  }

  private code = () => ({ project: 'demo-robot', version: 'a41b205', branch: 'arm-tuning', changed: true, built: '' });

  private warnings(run: Run): { level: string; text: string; at: number }[] {
    return run.lastSec - run.firstSec > 60 && this.drivenIn(run, run.endedAt ?? this.now()) > 45 ? [{ level: 'warning', text: 'The arm motor is getting warm', at: 45 }] : [];
  }

  recording(run: Run): Recording {
    const end = run.endedAt ?? this.now();
    const modes = this.game.phases.filter((phase) => phase.start + phase.duration > run.firstSec && phase.start < run.lastSec)
      .map((phase) => ({ mode: phase.robots, at: Math.max(0, phase.start - run.firstSec) })).filter(({ at }) => at * 1000 <= end - run.startsAt);
    return {
      id: `demo-${run.id}`, team: demoTeam, started: new Date(run.startsAt).toISOString(), seconds: tenth((end - run.startsAt) / 1000), goingOn: run.endedAt === null,
      byHand: false, modes, end: run.endedAt === null ? '' : 'disabled', title: '', note: '', result: '', starred: false, code: this.code(),
      batteryStart: 12.7, batteryLow: this.lowest(run), alerts: this.warnings(run), limits: [], marks: run.robotMarks, ...run.recording,
    };
  }

  private withRobot = () => this.runs.filter((run) => this.robotDrives(run) && run.startsAt <= this.now());

  recordings(): Recording[] {
    this.advance();
    return this.withRobot().map((run) => this.recording(run)).reverse();
  }

  recordedRun(id: string): Run {
    const run = this.withRobot().find((one) => `demo-${one.id}` === id);
    if (run === undefined) {
      throw new Refusal(404, 'there is no such recording');
    }
    return run;
  }

  markRobot(text: string): { at: number } {
    const run = this.current;
    if (run === null || this.now() < run.startsAt || !this.robotDrives(run)) {
      throw new Refusal(409, 'nothing is recorded now');
    }
    const at = tenth((this.now() - run.startsAt) / 1000);
    run.robotMarks.push({ at, text, by: 'You' });
    return { at };
  }

  robotNow(): LiveMessages['robot'] {
    this.advance();
    const { robot, current } = this;
    const driving = current !== null && this.now() >= current.startsAt && this.robotDrives(current);
    return {
      team: demoTeam, address: '10.99.91.2', connected: true, problem: '', age: 0.1, enabled: robot.enabled, mode: robot.mode, eStop: false,
      battery: Math.round(robot.battery * 100) / 100, batteryAge: 0.1, resting: false, code: this.code(),
      alerts: driving ? this.warnings(current).map(({ level, text }) => ({ level, text })) : [], recording: driving ? this.recording(current) : null, holder: this.holder,
    };
  }

  // Every message of the live connection, as it is now.
  messages(): Record<string, unknown> {
    this.advance();
    return {
      game: this.game, matchLoad: this.matchLoad(), matchTime: this.matchTime(), arenaStatus: this.arenaStatus(), realtimeScore: this.realtimeScore(),
      scoringStatus: this.recorded.scoringStatus, practice: this.practice(), robot: this.robotNow(), deviceFaults: [], practiceQueue: { Entries: [], MatchSize: 6 },
      eventStatus: { CycleTime: '', EarlyLateMessage: '' }, computers: { waiting: this.computersWaiting ? 1 : 0 }, notices: demoNotices(this.now()), ...this.displays,
    };
  }

  // Tells whoever listens, four times a second and after each press. Nothing runs while nobody does.
  listen(listener: (field: DemoField) => void): () => void {
    this.listeners.add(listener);
    this.ticking ??= setInterval(() => this.tell(), 250);
    return () => {
      this.listeners.delete(listener);
      if (this.listeners.size === 0 && this.ticking !== null) {
        clearInterval(this.ticking);
        this.ticking = null;
      }
    };
  }

  tell(): void {
    this.advance();
    this.listeners.forEach((listener) => listener(this));
  }
}
