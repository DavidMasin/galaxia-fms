// The parts of the robot's page that a Galaxia newer than 1.3.0 may have, each by itself: the check, the code
// that ran, the batteries.
// What the field does not have is null, and then there is no row and no word about it.

import type { FieldClient } from '@/api/client';
import type { Batteries, Battery, CodeEntry, CodeNow, RobotCheck } from '@/api/types-app-robot';
import type { Tone } from '@/components/ui';
import { ifThere } from '@/lib/programming';
import { ago, count } from '@/lib/words';
import { r } from '@/strings/app-robot';

export const loadCheck = (client: FieldClient, measure = false) => ifThere(() => client.get<RobotCheck>(`/api/v1/robot/check${measure ? '?measure=1' : ''}`, measure ? 15000 : undefined));
export const loadBatteries = (client: FieldClient) => ifThere(() => client.get<Batteries>('/api/v1/batteries'));

export const loadCode = (client: FieldClient) => ifThere(() => client.get<CodeNow>('/api/v1/robot/code'));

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
