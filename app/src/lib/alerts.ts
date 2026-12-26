// What somebody who is looking at another screen of the app has to hear about: a robot that lost its link during a
// match, a field device that failed, and a team whose turn comes.

import type { ArenaStatus, DeviceFault, QueueState } from '@/api/types';
import { t } from '@/strings';

export interface Snapshot { status?: ArenaStatus; faults?: DeviceFault[]; queue?: QueueState }
export interface Alert { key: string; text: string; bad: boolean; page: '/field' | '/event/queue' }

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
  return alerts;
}

// Whether a robot is linked again, after which its alert says something that is no longer so.
export function isOver(alert: Alert, status: ArenaStatus | undefined): boolean {
  const station = alert.key.startsWith('link.') ? status?.AllianceStations[alert.key.slice('link.'.length)] : undefined;
  return station !== undefined && (station.DsConn?.RobotLinked === true || status?.MatchState !== running);
}
