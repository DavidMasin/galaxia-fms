// What somebody who is looking at another screen of the app has to hear about: a robot that lost its link during a
// match, a field device that failed, a team whose turn comes, a computer that waits to be let in, and robot code that failed.

import type { ArenaStatus, DeviceFault, LiveMessages, QueueState } from '@/api/types';
import { short } from '@/lib/access';
import { t } from '@/strings';

export interface Snapshot {
  status?: ArenaStatus; faults?: DeviceFault[]; queue?: QueueState; computers?: LiveMessages['computers']; robot?: LiveMessages['robot'];
}
export interface Alert { key: string; text: string; bad: boolean; page: '/field' | '/event/queue' | '/more/programming' | '/more/programming/computers' }

const running = 2;
const faultKey = (fault: DeviceFault) => `fault.${fault.device}.${fault.binding}.${fault.time}`;

function linkLost(before: ArenaStatus, now: ArenaStatus): Alert[] {
  // With another match, or before and after one, robots come and go without anything being wrong.
  if (before.MatchId !== now.MatchId || before.MatchState !== running || now.MatchState !== running) {
    return [];
  }
  return Object.entries(now.AllianceStations).flatMap(([id, station]) => {
    const was = before.AllianceStations[id];
    if (station.Bypass || !station.Team || !was?.DsConn?.RobotLinked || station.DsConn?.RobotLinked) {
      return [];
    }
    return [{ key: `link.${id}`, text: t.alerts.robotLost(station.Team.Id, id), bad: true, page: '/field' as const }];
  });
}

// What came since the snapshot before. What was so already when the app connected is on the screens and needs no alert.
export function newAlerts(before: Snapshot, now: Snapshot, team: number): Alert[] {
  const alerts = before.status && now.status ? linkLost(before.status, now.status) : [];
  if (before.faults && now.faults) {
    const known = new Set(before.faults.map(faultKey));
    alerts.push(...now.faults.filter((fault) => !known.has(faultKey(fault))).map((fault) => (
      { key: faultKey(fault), text: t.alerts.deviceFault(fault.device, fault.reason), bad: true, page: '/field' as const }
    )));
  }
  if (team > 0 && before.queue && now.queue) {
    // Those who play the next match are the first of the queue, as many as a match takes.
    const isNext = (queue: QueueState) => (queue.Entries ?? []).slice(0, queue.MatchSize).some((entry) => entry.TeamId === team);
    if (isNext(now.queue) && !isNext(before.queue)) {
      alerts.push({ key: 'queue', text: t.alerts.next(team), bad: false, page: '/event/queue' });
    }
  }
  // The field sends this only to those who may let one in. It only opens the screen that shows the code.
  if (before.computers && now.computers && now.computers.waiting > before.computers.waiting) {
    alerts.push({ key: 'computers', text: t.computers.alert, bad: false, page: '/more/programming/computers' });
  }
  if (before.robot && now.robot) {
    const known = new Set((before.robot.alerts ?? []).map((alert) => alert.text));
    const failed = (now.robot.alerts ?? []).find((alert) => alert.level === 'error' && !known.has(alert.text));
    if (failed !== undefined) {
      alerts.push({ key: 'robot', text: `${t.programming.failed}: ${short(failed.text, 100)}`, bad: true, page: '/more/programming' });
    }
  }
  return alerts;
}

// Whether an alert says something that is no longer so: the robot is linked again, or nobody waits any more.
export function isOver(alert: Alert, status: ArenaStatus | undefined, computers?: LiveMessages['computers']): boolean {
  if (alert.key === 'computers') {
    return computers?.waiting === 0;
  }
  const station = alert.key.startsWith('link.') ? status?.AllianceStations[alert.key.slice('link.'.length)] : undefined;
  return station !== undefined && (station.DsConn?.RobotLinked === true || status?.MatchState !== running);
}
