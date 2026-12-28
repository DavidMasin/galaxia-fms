// The robots' logs: a sample every half second of a match, test matches included.

export interface RobotLog {
  match: string;
  matchType: string;
  team: number;
  station: string;
  start: string;
  samples: {
    time: number[]; connected: boolean[]; enabled: boolean[]; battery: (number | null)[]; tripMs: (number | null)[];
    lost: number[];
  };
  report: {
    verdict: string; findings: string[] | null; lostPackets: number; lossPercent: number; robotDownSec: number;
    tripTimeMs: { max: number }; batteryVolts: { min: number; count?: number };
  } | null;
}
export interface RobotLogs { brownoutRiskVolts: number; logs: RobotLog[] | null }

const hour = 3600000;
const longestAsk = 6 * hour; // The field answers for no longer stretch at a time.

export type LogDay = 'now' | 'today' | 'yesterday';

// The stretches of time to ask for, newest first. A day is the phone's, from midnight to midnight.
export function stretches(day: LogDay, now = new Date()): { from: string; to: string }[] {
  const midnight = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime();
  const yesterday = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1).getTime();
  const [start, end] = day === 'now' ? [now.getTime() - 2 * hour, now.getTime()]
    : day === 'today' ? [midnight, now.getTime()] : [yesterday, midnight];
  const parts: { from: string; to: string }[] = [];
  for (let to = end; to > start; to -= longestAsk) {
    parts.push({ from: new Date(Math.max(start, to - longestAsk)).toISOString(), to: new Date(to).toISOString() });
  }
  return parts;
}

export function logsPath({ from, to }: { from: string; to: string }): string {
  return `/api/v1/match_logs?from=${encodeURIComponent(from)}&to=${encodeURIComponent(to)}`;
}

// A match that ran across the end of a stretch is in both.
export function joined(parts: RobotLogs[]): RobotLog[] {
  const seen = new Map<string, RobotLog>();
  for (const log of parts.flatMap((part) => part.logs ?? [])) {
    seen.set(`${log.start} ${log.station} ${log.team}`, log);
  }
  return [...seen.values()].sort((a, b) => b.start.localeCompare(a.start) || a.station.localeCompare(b.station));
}

// The times the robot was away, as stretches of the match.
export function outages(log: RobotLog): { from: number; to: number }[] {
  const { time, connected } = log.samples;
  const found: { from: number; to: number }[] = [];
  let since: number | null = null;
  time.forEach((at, index) => {
    if (!connected[index] && since === null) {
      since = at;
    } else if (connected[index] && since !== null) {
      found.push({ from: since, to: at });
      since = null;
    }
  });
  if (since !== null && time.length > 0) {
    found.push({ from: since, to: time[time.length - 1] });
  }
  return found;
}

// The line of a value over time in pieces, broken where there is no value.
export function pieces(time: number[], values: (number | null)[]): { x: number; y: number }[][] {
  const lines: { x: number; y: number }[][] = [];
  let line: { x: number; y: number }[] = [];
  time.forEach((x, index) => {
    const y = values[index] ?? null;
    if (y === null) {
      line = [];
      return;
    }
    if (line.length === 0) {
      lines.push(line);
    }
    line.push({ x, y });
  });
  return lines;
}
