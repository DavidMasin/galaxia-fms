// What the programming team sees of its robot on the phone: the robot's own values, as the field's computer reads them.
// The field only reads the robot. What it says is never a reason to believe that the robot cannot move.

import type { FieldClient } from '@/api/client';
import type { Recording, RobotComputers, RobotNow, RobotValue, WaitingComputer } from '@/api/types';
import type { Tone } from '@/components/ui';
import { t } from '@/strings';

// Older than this, what the robot said is not what it does now.
export const freshForMs = 2000;
const batteryForMs = 5000;

// Loads what a Galaxia of before does not have: null then, and its row or screen says so or is not there.
export async function ifThere<T>(load: () => Promise<T>): Promise<T | null> {
  try {
    return await load();
  } catch (error) {
    if ([404, 405].includes((error as { status?: number }).status ?? 0)) {
      return null;
    }
    throw error;
  }
}

// heardAt is when the robot last said something, by the phone's clock; null if it is not connected.
export interface SeenRobot extends RobotNow { heardAt: number | null }

export function seenRobot(robot: RobotNow, askedAt: number): SeenRobot {
  // Counted from the question and not from the answer: on a slow Wi-Fi it is then rather too old than too new.
  const heardAt = robot.connected && robot.age !== null ? askedAt - (robot.age ?? 0) * 1000 : null;
  return { ...robot, heardAt };
}

// The battery is said less often than the rest, so it has an age of its own.
export function batteryNow(robot: SeenRobot, now: number): number | null {
  const older = Math.max(0, (robot.batteryAge ?? 0) - (robot.age ?? 0)) * 1000;
  return isFresh(robot, now) && now - robot.heardAt! + older <= batteryForMs ? robot.battery : null;
}

export async function loadRobot(client: FieldClient): Promise<SeenRobot | null> {
  const askedAt = Date.now();
  const robot = await ifThere(() => client.get<RobotNow>('/api/v1/robot'));
  return robot === null ? null : seenRobot(robot, askedAt);
}

export function isFresh(robot: SeenRobot, now: number): boolean {
  return robot.heardAt !== null && now - robot.heardAt <= freshForMs;
}

// What the robot does, in words. Never in green: an enabled robot is one to stay away from, and a disabled one can be
// enabled by its driver at any moment.
export function robotState(robot: SeenRobot, now: number): { text: string; tone: Tone } {
  if (!isFresh(robot, now)) {
    return { text: robot.connected ? t.programming.notKnown : t.programming.noLink, tone: 'muted' };
  }
  if (robot.eStop) {
    return { text: t.programming.eStopped, tone: 'bad' };
  }
  if (robot.enabled === null || robot.enabled === undefined) {
    return { text: t.programming.notKnown, tone: 'muted' };
  }
  if (!robot.enabled) {
    return { text: t.programming.disabled, tone: 'normal' };
  }
  const mode = t.programming.modes[robot.mode as keyof typeof t.programming.modes];
  return { text: mode ? t.programming.enabledIn(mode) : t.programming.enabled, tone: 'warn' };
}

export function valueText({ value, unit }: Pick<RobotValue, 'unit'> & { value?: unknown }): string {
  if (value === null || value === undefined) {
    return '';
  }
  const one = (each: unknown) => (typeof each === 'number' ? String(Math.round(each * 1000) / 1000) : typeof each === 'object' ? JSON.stringify(each) : String(each));
  const text = typeof value === 'boolean' ? (value ? t.yes : t.no) : Array.isArray(value) ? value.map(one).join(', ') : one(value);
  const letters = [...text];
  return `${letters.length > 60 ? `${letters.slice(0, 59).join('')}…` : text}${unit ? ` ${unit}` : ''}`;
}

// Only these have a line over time.
export function canChart(value: Pick<RobotValue, 'kind'>): boolean {
  return value.kind === 'number' || value.kind === 'flag';
}

// The line of a value over time. The robot says a value only when it changes, so it holds from one time to the next, and
// the last one until end. It is broken where there was no value.
export function heldLine(times: number[], values: (number | null)[], end: number): { x: number; y: number }[][] {
  const lines: { x: number; y: number }[][] = [];
  let line: { x: number; y: number }[] | null = null;
  times.forEach((x, index) => {
    const y = values[index] ?? null;
    line?.push({ x, y: line[line.length - 1].y });
    if (y === null) {
      line = null;
      return;
    }
    if (line === null) {
      lines.push(line = []);
    }
    line.push({ x, y });
  });
  const last = line as { x: number; y: number }[] | null;
  if (last !== null && last[last.length - 1].x < end) {
    last.push({ x: end, y: last[last.length - 1].y });
  }
  return lines;
}

// A name says most at its end, and its folders tell two of the same name apart.
export function splitName(name: string): { last: string; folder: string } {
  const at = name.replace(/\/+$/, '').lastIndexOf('/');
  return at < 0 ? { last: name, folder: '' } : { last: name.slice(at + 1), folder: name.slice(0, at) };
}

export function seriesQuery(names: string[], more: Record<string, number>): string {
  return [...names.map((name) => `name=${encodeURIComponent(name)}`), ...Object.entries(more).map(([key, value]) => `${key}=${value}`)].join('&');
}

export function lasted(seconds: number): string {
  const whole = Math.round(seconds);
  return whole < 60 ? `${whole} s` : `${Math.floor(whole / 60)}:${String(whole % 60).padStart(2, '0')} min`;
}

// A recording has the name somebody gave it, or else says what the robot did in it.
export function recordingTitle(recording: Pick<Recording, 'title' | 'modes'>): string {
  const modes = (recording.modes ?? []).filter(({ mode }) => mode !== 'disabled').map(({ mode }) => t.programming.modes[mode as keyof typeof t.programming.modes] ?? mode).filter(Boolean);
  // Teleop, a rest and teleop again is one word.
  const different = [...new Set(modes)];
  const words = different.join(', ');
  return recording.title || (words && words[0].toUpperCase() + words.slice(1)) || t.programming.recording;
}

// A recording gives all its values at once, and the robot now only those that were searched for.
export function found(answer: { total?: number; values: RobotValue[] } | RobotValue[], search: string, most: number): { total: number; values: RobotValue[] } {
  if (!Array.isArray(answer) && answer.total !== undefined) {
    return { total: answer.total, values: answer.values };
  }
  const words = search.toLowerCase().split(/\s+/).filter(Boolean);
  const values = (Array.isArray(answer) ? answer : answer.values).filter(({ name }) => words.every((word) => name.toLowerCase().includes(word)));
  return { total: values.length, values: values.slice(0, most) };
}

export const loadComputers = (client: FieldClient) => ifThere(() => client.get<RobotComputers>('/api/v1/computers'));

// Whether this field has anything for the programming page. Everybody who may watch sees the devices. Its computers can be asked for while the field app is off.
export async function hasProgramming(client: FieldClient, mayRobot: boolean, mayLetIn: boolean): Promise<boolean> {
  if (mayRobot && await ifThere(() => client.get('/api/v1/robot')) !== null) {
    return true;
  }
  if (await ifThere(() => client.get('/api/v1/bench')) !== null) {
    return true;
  }
  if (!mayLetIn) {
    return false;
  }
  try {
    return await loadComputers(client) !== null;
  } catch (error) {
    return (error as { status?: number }).status === 502;
  }
}

// What letting this computer in sends: with the code and the wishes the person saw, so that the field can refuse if the
// computer has another code by now, or wants more.
export function letInBody(computer: WaitingComputer, ends: '' | 'tonight' | 'week') {
  return { letIn: true, ends, code: computer.code, wants: computer.wants ?? [] };
}

// Of the computers that ask on the access page, those that are not let in on the page for new computers. A driver station
// is on both, and the other page has its code, and gives it the robot too.
export function onlyHere<T extends { key: string }>(asking: T[], computers: RobotComputers | null): T[] {
  return asking.filter(({ key }) => !(computers?.waiting ?? []).some((one) => one.key === key));
}

// Letting in needs a code to compare, whatever else the field says.
export function mayAnswer(computer: Pick<WaitingComputer, 'mayLetIn' | 'code'>): boolean {
  return computer.mayLetIn && computer.code.trim() !== '';
}

export const isStation = (computer: Pick<WaitingComputer, 'wants' | 'station'>) => computer.station === true || (computer.wants ?? []).includes('field_mode');

// How long a computer is let in for, as the person chose it, or as it has to be.
export function endsOf(computer: Pick<WaitingComputer, 'wants' | 'station'>, chosen: string | undefined): '' | 'tonight' | 'week' {
  if (isStation(computer)) {
    return '';
  }
  return chosen === 'tonight' || chosen === '' ? chosen : 'week';
}
