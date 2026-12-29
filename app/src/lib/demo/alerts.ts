// The notices of the demo field, which is made up and asks nobody. The types are those of the demo's index.ts.

import type { FieldNotices } from '@/api/types-alerts';

interface DemoAsk { params: string[]; query: Record<string, string[]>; body: any; now: number }
interface DemoRoute { method: string; path: RegExp; answer: (ask: DemoAsk) => unknown }

const minute = 60000;

// Also what the live connection sends as "notices".
export function demoNotices(now: number): FieldNotices {
  const at = (minutesAgo: number) => new Date(now - minutesAgo * minute).toISOString();
  return {
    now: at(0),
    seen: 2,
    notices: [
      {
        id: 2, key: 'robot.battery', kind: 'battery', level: 'warning', title: 'The robot\'s battery is low',
        text: 'It is under 11.9 V while the robot is disabled. Change it.', page: '/robot', at: at(12), overAt: at(8), count: 1,
      },
      {
        id: 1, key: 'computers.waiting', kind: 'computer', level: 'warning', title: 'A computer asks to be let in',
        text: 'Pit laptop. Check that it shows the same code.', page: '/setup/access', at: at(40), overAt: at(39), count: 1,
      },
    ],
  };
}

export const alertsRoutes: DemoRoute[] = [
  { method: 'GET', path: /^\/api\/v1\/notices$/, answer: ({ now }) => demoNotices(now) },
  { method: 'POST', path: /^\/api\/v1\/notices\/seen$/, answer: ({ body }) => ({ seen: Number(body?.id) || 0 }) },
];
