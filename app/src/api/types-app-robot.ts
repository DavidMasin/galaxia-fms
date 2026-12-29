// What a Galaxia newer than 1.3.0 says about the robot beside its own values. Each has a route of its own, and one that
// is not there gives nothing to show. Numbers the field does not know are null.

import type { RobotCode } from '@/api/types';

// GET /api/v1/robot/check
export interface CheckLine { id: string; name?: string; state: string; words: string; fix?: string; quote?: string }
// In a recording: what the field's sensors saw while it went on.
export interface FieldMark { at: number; text: string; source: string; exactMs?: number }
export interface RobotCheck {
  at?: string;
  // ok, warn or bad, and nothing while no line can be judged.
  state: string;
  words: string;
  lines: CheckLine[] | null;
  notKnown?: Omit<CheckLine, 'state'>[] | null;
}

// GET /api/v1/batteries
export interface Battery {
  id: string; name: string; note?: string; aside?: boolean; retired?: boolean; inRobot?: boolean; restingSince?: string | null;
  chargedAt?: string | null; lastUsed?: string | null; uses?: number; low?: number | null;
  tired?: { level: string; words: string } | null;
}
export interface Batteries {
  current: { battery: string; name: string; since: string; by?: string; seconds?: number; uses?: number; low?: number | null } | null;
  // Asked when the voltage says that the battery may have been changed.
  question?: { at: string; kind: string; words: string; guess?: string } | null;
  advice?: { level: string; words: string } | null;
  next?: { battery: string; name: string; words: string } | null;
  batteries: Battery[] | null;
}

// In GET /api/v1/bench
export interface MeasureGroup {
  key: string; code: RobotCode | null; trying?: string; words?: string; count: number; missed?: number; best: number | null; average: number | null; spread: number | null;
}
export interface Measurement {
  id: string; name: string; kind: string; unit: string; startText?: string; stopText?: string; since?: string | null; last: number | null; note?: string;
  verdict?: { state: string; words: string } | null; groups: MeasureGroup[] | null;
}
export interface BenchMeasurements { trying?: string; measurements?: Measurement[] | null }

// GET /api/v1/robot/code and /api/v1/robot/code/journal
export interface CodeEntry {
  id: string; at: string; kind?: string; words: string; project?: string; version?: string; branch?: string; changed?: boolean; built?: string;
  // Where and by whom it was built, as the code itself says; and the computers that were let in and there. Neither says
  // who put it on.
  message?: string; builtOn?: string; builtBy?: string; computers?: string[] | null; starts?: string[] | null; note?: string; by?: string;
  recordings?: { id: string; started: string; seconds: number; title?: string; result?: string; driver?: string }[] | null;
  secondsDriven?: number; batteryLow?: number | null;
}
// running is null while the robot does not answer; last is then the newest one.
export interface CodeNow { connected: boolean; running: CodeEntry | null; last?: CodeEntry | null }
export interface CodeJournal { entries: CodeEntry[] | null; more?: boolean }
