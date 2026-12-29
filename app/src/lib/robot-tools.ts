// The parts of the robot's page that a Galaxia newer than 1.3.0 may have, each by itself: the check, the code
// that ran, the batteries.
// What the field does not have is null, and then there is no row and no word about it.

import type { FieldClient } from '@/api/client';
import type { Batteries, Battery, CheckLine, CodeEntry, CodeJournal, CodeNow, RobotCheck } from '@/api/types-app-robot';
import type { Tone } from '@/components/ui';
import { ifThere } from '@/lib/programming';
import { ago, count } from '@/lib/words';
import { r } from '@/strings/app-robot';

// These routes are newer than the app may be, so whatever words are missing are taken as empty: a hole must not break a screen.
const wholeList = <T extends object>(list: (T | null)[] | null | undefined): T[] => (Array.isArray(list) ? list.filter((one): one is T => one !== null && typeof one === 'object') : []);
const words = (text: unknown) => (typeof text === 'string' ? text : '');
const wholeLine = (line: Partial<CheckLine>, index: number): CheckLine => ({ ...line, id: words(line.id) || `line${index}`, state: words(line.state), words: words(line.words), fix: words(line.fix), quote: words(line.quote) });
const wholeEntry = (entry: Partial<CodeEntry>): CodeEntry => ({ ...entry, id: words(entry.id) || words(entry.at), at: words(entry.at), words: words(entry.words), recordings: wholeList(entry.recordings) });

export function wholeCheck(answer: Partial<RobotCheck> | null | undefined): RobotCheck {
  return { state: words(answer?.state), words: words(answer?.words), lines: wholeList(answer?.lines).map(wholeLine), notKnown: wholeList(answer?.notKnown).map(wholeLine) };
}

export function wholeCode(answer: Partial<CodeNow> | null | undefined): CodeNow {
  return { connected: answer?.connected === true, running: answer?.running ? wholeEntry(answer.running) : null, last: answer?.last ? wholeEntry(answer.last) : null };
}

export function wholeBatteries(answer: Partial<Batteries> | null | undefined): Batteries {
  const { current, question, next, advice } = answer ?? {};
  return {
    batteries: wholeList(answer?.batteries).filter(({ id }) => words(id) !== '').map((battery) => ({ ...battery, name: words(battery.name) || battery.id })),
    current: current ? { ...current, name: words(current.name) || words(current.battery) } : null,
    question: question ? { ...question, words: words(question.words) } : null,
    next: next ? { ...next, name: words(next.name) || words(next.battery), words: words(next.words) } : null,
    advice: advice ? { level: words(advice.level), words: words(advice.words) } : null,
  };
}

export const loadCheck = (client: FieldClient, measure = false) => ifThere(async () => wholeCheck(await client.get(`/api/v1/robot/check${measure ? '?measure=1' : ''}`, measure ? 15000 : undefined)));
export const loadBatteries = (client: FieldClient) => ifThere(async () => wholeBatteries(await client.get('/api/v1/batteries')));

export const loadCode = (client: FieldClient) => ifThere(async () => wholeCode(await client.get('/api/v1/robot/code')));
export const loadJournal = (client: FieldClient, query: string) => ifThere(async () => (
  wholeList((await client.get<Partial<CodeJournal> | null>(`/api/v1/robot/code/journal?${query}`))?.entries).map(wholeEntry)
));

export interface Tools { check: RobotCheck | null; code: CodeNow | null; batteries: Batteries | null }

// A part that fails for another reason is there, but says nothing now: its own screen says what is wrong.
export async function loadTools(client: FieldClient): Promise<Tools> {
  const [check, code, batteries] = await Promise.all([
    loadCheck(client).catch(() => ({ state: '', words: '', lines: null })),
    loadCode(client).catch(() => ({ connected: false, running: null })),
    loadBatteries(client).catch(() => ({ current: null, batteries: null })),
  ]);
  return { check, code, batteries };
}

// A state the app does not know is one to look at. No line is green when it is not said to be ok.
export function checkMark(state: string): { icon: 'check' | 'warning' | 'cross' | 'circle'; tone: Tone; word: string } {
  switch (state) {
    case 'ok':
      return { icon: 'check', tone: 'good', word: r.check.ok };
    case 'bad':
      return { icon: 'cross', tone: 'bad', word: r.check.bad };
    case '':
      return { icon: 'circle', tone: 'muted', word: r.check.unknown };
    default:
      return { icon: 'warning', tone: 'warn', word: r.check.warn };
  }
}

// The battery that a label's code names. The label holds the address of the battery's page in the FMS, which can have
// another host by now, so only its name counts, and only if the field knows it.
export function scannedBattery(text: string, batteries: Battery[] | null | undefined): Battery | null {
  const id = /^https?:\/\/[^/\s]+\/batteries\/([^/?#\s]+)\/?$/i.exec(text.trim())?.[1];
  if (id === undefined) {
    return null;
  }
  try {
    const plain = decodeURIComponent(id);
    return (batteries ?? []).find((battery) => battery.id === plain) ?? null;
  } catch {
    return null;
  }
}

export function batteryDetail(battery: Battery, now = Date.now()): string {
  return [
    battery.tired && !['', 'unknown', 'good'].includes(battery.tired.level) ? battery.tired.words : '',
    battery.aside ? r.batteries.aside : '',
    battery.inRobot || !battery.restingSince ? '' : r.batteries.resting(ago(battery.restingSince, now)),
    battery.uses ? count(battery.uses, r.batteries.use) : '',
    battery.note ?? '',
  ].filter(Boolean).join(', ');
}

// The one in the robot first, then what can be put in, and what was put aside last. Retired ones are not offered.
export function inHand(batteries: Battery[] | null): Battery[] {
  const place = (battery: Battery) => (battery.inRobot ? 0 : battery.aside ? 2 : 1);
  return (batteries ?? []).filter((battery) => !battery.retired || battery.inRobot)
    .sort((a, b) => place(a) - place(b) || a.name.localeCompare(b.name, undefined, { numeric: true }));
}

// What names a program in a line: its commit, and what was not committed with it.
export function codeName(entry: Pick<CodeEntry, 'version' | 'project' | 'changed'> | null | undefined): string {
  return entry ? [entry.version || entry.project || '', entry.changed ? r.code.dirty : ''].filter(Boolean).join(' ') : '';
}

export const lastStart = (entry: Pick<CodeEntry, 'at' | 'starts'>) => (entry.starts ?? []).at(-1) ?? entry.at;
