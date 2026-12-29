import type { ArenaStatus } from '@/api/types';
import { isOver, newAlerts, type Snapshot } from '../alerts';

const status = (linked: boolean, state = 2, bypass = false, match = 1) => ({
  MatchId: match, MatchState: state,
  AllianceStations: { R1: { Team: { Id: 5987 }, Bypass: bypass, DsConn: { RobotLinked: linked } } },
}) as unknown as ArenaStatus;

test('a robot that loses its link in a match gives an alert until it is back', () => {
  const [alert, ...others] = newAlerts({ status: status(true) }, { status: status(false) }, 0);
  expect(alert.text).toContain('5987');
  expect(others).toEqual([]);
  expect(isOver(alert, status(false))).toBe(false);
  expect(isOver(alert, status(true))).toBe(true);
  expect(isOver(alert, status(false, 3))).toBe(true);
});

test('a link that goes away for a known reason gives none', () => {
  for (const [before, now] of [
    [status(false), status(false)], [status(true, 0), status(false, 0)], [status(true, 2), status(false, 3)],
    [status(true), status(false, 2, true)], [status(true), status(false, 2, false, 2)],
  ]) {
    expect(newAlerts({ status: before }, { status: now }, 0)).toEqual([]);
  }
  expect(newAlerts({}, { status: status(false) }, 0)).toEqual([]);
});

test('only new device faults give an alert', () => {
  const fault = (device: string) => ({ device, binding: 'b', reason: 'offline', time: '1' });
  expect(newAlerts({ faults: [fault('a')] }, { faults: [fault('a'), fault('c')] }, 0).map((one) => one.key)).toEqual(['fault.c.b.1']);
  expect(newAlerts({}, { faults: [fault('a')] }, 0)).toEqual([]);
});

test('a team hears once that it is next', () => {
  const queue = (position: number) => ({
    Entries: Array.from({ length: 4 }, (_, index) => ({
      Id: index, TeamId: index + 1 === position ? 5987 : index + 1, Note: '', JoinedAt: '', Position: index + 1,
    })),
    MatchSize: 2,
  });
  expect(newAlerts({ queue: queue(3) }, { queue: queue(2) }, 5987)).toHaveLength(1);
  expect(newAlerts({ queue: queue(2) }, { queue: queue(1) }, 5987)).toEqual([]);
  expect(newAlerts({ queue: queue(3) }, { queue: queue(2) }, 254)).toEqual([]);
});

test('a computer that begins to wait gives an alert until nobody waits', () => {
  const [alert] = newAlerts({ computers: { waiting: 0 } }, { computers: { waiting: 1 } }, 0);
  expect(alert.page).toBe('/more/programming/computers');
  expect(isOver(alert, undefined, { waiting: 1 })).toBe(false);
  expect(isOver(alert, undefined, { waiting: 0 })).toBe(true);
  expect(newAlerts({ computers: { waiting: 1 } }, { computers: { waiting: 0 } }, 0)).toEqual([]);
  expect(newAlerts({}, { computers: { waiting: 1 } }, 0)).toEqual([]);
});

test('only a new error of the robot gives an alert', () => {
  const robot = (...alerts: { level: string; text: string }[]) => ({ robot: { alerts } }) as unknown as Snapshot;
  const [error, warning] = [{ level: 'error', text: 'CAN' }, { level: 'warning', text: 'warm' }];
  expect(newAlerts(robot(), robot(error, warning), 0).map((one) => one.key)).toEqual(['robot']);
  expect(newAlerts(robot(error), robot(error), 0)).toEqual([]);
});
