// Made-up answers for the demo field: the check, the code and the batteries of a robot that is not there. Only data.

import type { Batteries, CodeEntry, CodeJournal, CodeNow, RobotCheck } from '@/api/types-app-robot';

interface Ask { body: unknown; now: number }
interface Route { method: string; path: RegExp; answer: (ask: Ask) => unknown }

const before = (now: number, minutes: number) => new Date(now - minutes * 60000).toISOString();
let inRobot = '3';
let note = '';

// For when somebody leaves the demo: the next one starts from the beginning.
export function resetAppRobotDemo(): void {
  inRobot = '3';
  note = '';
}

function entries(now: number): CodeEntry[] {
  return [
    { id: 'demo-2', at: before(now, 25), kind: 'new', words: 'other code than before', project: 'demo-robot', version: 'd3m0b02', branch: 'arm', changed: true, note, starts: [before(now, 25)], recordings: [], secondsDriven: 140 },
    { id: 'demo-1', at: before(now, 80), kind: 'first', words: 'the first code of the day', project: 'demo-robot', version: 'd3m0a01', branch: 'main', changed: false, note: 'The arm swings too far', starts: [before(now, 80)], recordings: [], secondsDriven: 310 },
  ];
}

function batteries(now: number): Batteries {
  const all = ['1', '2', '3', '4'].map((name, index) => ({
    id: name, name, inRobot: name === inRobot, restingSince: name === inRobot ? null : before(now, 60 + 40 * index), uses: 12 + 5 * index,
  }));
  return { current: { battery: inRobot, name: inRobot, since: before(now, 25), by: 'Demo', low: 9.6 }, batteries: all };
}

export const appRobotRoutes: Route[] = [
  {
    method: 'GET', path: /^\/api\/v1\/robot\/check$/,
    answer: ({ now }): RobotCheck => ({
      at: new Date(now).toISOString(), state: 'warn', words: 'one thing to look at',
      lines: [
        { id: 'battery', name: 'Battery', state: 'warn', words: '12.1 V at rest.', fix: 'Put a charged battery in.' },
        { id: 'can', name: 'CAN bus', state: 'ok', words: 'No errors in the last minute.' },
      ],
      notKnown: [{ id: 'disk', name: 'Disk', words: 'The program does not say it.' }],
    }),
  },
  { method: 'GET', path: /^\/api\/v1\/robot\/code$/, answer: ({ now }): CodeNow => ({ connected: true, running: entries(now)[0] }) },
  { method: 'GET', path: /^\/api\/v1\/robot\/code\/journal$/, answer: ({ now }): CodeJournal => ({ entries: entries(now) }) },
  {
    method: 'PATCH', path: /^\/api\/v1\/robot\/code\/journal\/demo-2$/,
    answer: ({ now, body }) => {
      note = (body as { note?: string }).note ?? '';
      return entries(now)[0];
    },
  },
  { method: 'GET', path: /^\/api\/v1\/batteries$/, answer: ({ now }) => batteries(now) },
  {
    method: 'POST', path: /^\/api\/v1\/batteries\/current$/,
    answer: ({ now, body }) => {
      inRobot = (body as { battery?: string }).battery || inRobot;
      return batteries(now);
    },
  },
];
