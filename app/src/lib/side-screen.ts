// The robot's side screen: what was chosen for it, and how it is written so that it reads from a step away.
//
// What was chosen is one of the robot's values or one of the field's sensors. Kept as "robot:<name>" and
// "field:<device>/<channel>", on the phone: the values pinned on the FMS's Robot page are what others look at.

import type { FieldClient } from '@/api/client';
import type { DeviceList, RobotNow, RobotSeries, RobotValue } from '@/api/types';
import { readingText } from '@/lib/channel';
import { freshForMs, isFresh, loadRobot, type SeenRobot, seriesQuery, splitName, valueText } from '@/lib/programming';

export const mostChosen = 6;
export const batterySeconds = 60;

const robotMark = 'robot:';
const fieldMark = 'field:';
export const robotItem = (name: string) => robotMark + name;
export const sensorItem = (device: string, channel: string) => `${fieldMark}${device}/${channel}`;

export interface Tile {
  item: string;
  title: string;
  detail: string;
  // Null when it is not known now, whatever it was a moment ago.
  text: string | null;
  unit: string;
  over: boolean;
}

export function readChosen(kept: string | null, pins: string[] | null | undefined): string[] {
  if (kept !== null) {
    try {
      const items = JSON.parse(kept) as unknown;
      if (Array.isArray(items)) {
        return items.filter((item): item is string => typeof item === 'string' && (item.startsWith(robotMark) || item.startsWith(fieldMark))).slice(0, mostChosen);
      }
    } catch {
      // As if nobody had chosen.
    }
  }
  return (pins ?? []).slice(0, mostChosen).map(robotItem);
}

export const robotNames = (chosen: string[]) => chosen.filter((item) => item.startsWith(robotMark)).map((item) => item.slice(robotMark.length));
export const showsSensor = (chosen: string[]) => chosen.some((item) => item.startsWith(fieldMark));

// A number with as many places as can be read while it changes: always the same for its size, so that it does not jump.
export function bigText(value: Pick<RobotValue, 'value'>): string {
  if (typeof value.value === 'number') {
    const size = Math.abs(value.value);
    const text = value.value.toFixed(size >= 100 ? 0 : size >= 10 ? 1 : 2);
    return /^-0\.?0*$/.test(text) ? text.slice(1) : text;
  }
  return valueText({ value: value.value });
}

// at is when it was asked for, by the phone's clock: the age of the field's sensors, which say none themselves.
export interface Side { at: number; robot: SeenRobot; pins: string[]; values: RobotValue[]; devices: DeviceList | null }

// All of it in one go, so that what is shown is never newer than the word of the robot it goes by. Null: an older Galaxia.
export async function loadSide(client: FieldClient, kept: string | null): Promise<Side | null> {
  const at = Date.now();
  const robot = await loadRobot(client);
  if (robot === null) {
    return null;
  }
  const pins = (robot as RobotNow & { pins?: string[] | null }).pins ?? [];
  const chosen = readChosen(kept, pins);
  const names = robotNames(chosen);
  const [values, devices] = await Promise.all([
    names.length === 0 ? [] : client.get<{ values: RobotValue[] | null }>(`/api/v1/robot/values?${seriesQuery(names, { limit: mostChosen })}`).then((answer) => answer.values ?? []),
    showsSensor(chosen) ? client.get<DeviceList>('/api/v1/devices').catch(() => null) : null,
  ]);
  return { at, robot, pins, values, devices };
}

export function tilesOf(side: Side, chosen: string[], now: number): Tile[] {
  const fresh = isFresh(side.robot, now);
  return chosen.map((item) => {
    if (item.startsWith(robotMark)) {
      const name = item.slice(robotMark.length);
      const value = side.values.find((one) => one.name === name);
      const { last, folder } = splitName(name);
      const known = fresh && value !== undefined && value.value !== null && value.value !== undefined;
      return {
        item, title: last.replace('#', ' '), detail: folder, text: known ? bigText(value) : null, unit: value?.unit ?? '',
        over: known && (side.robot.limits ?? []).some((limit) => limit.topic === name && limit.over),
      };
    }
    const path = item.slice(fieldMark.length);
    const at = path.indexOf('/');
    const device = side.devices?.devices.find(({ id }) => id === path.slice(0, at));
    const channel = device?.channels.find(({ id }) => id === path.slice(at + 1));
    const known = now - side.at <= freshForMs && device?.online === true && channel !== undefined && channel.value !== null && channel.value !== undefined;
    return {
      item, title: channel?.name || path.slice(at + 1), detail: device?.name || path.slice(0, at),
      text: known ? (typeof channel.value === 'number' && channel.type !== 'digital' ? bigText(channel) : readingText({ ...channel, unit: '' })) : null, unit: channel?.unit ?? '', over: false,
    };
  });
}

// The value the field takes the battery from (batteryRank in robotdata/state.go), so that the graph fits the number.
export function batteryName(names: string[]): string | null {
  return names.find((name) => name.toLowerCase().endsWith('/batteryvoltage')) ?? (names.includes('/sys/battery') ? '/sys/battery' : null);
}

export async function loadBatteryLine(client: FieldClient): Promise<RobotSeries | null> {
  const { values } = await client.get<{ values: RobotValue[] | null }>('/api/v1/robot/values?search=battery&limit=200');
  const name = batteryName((values ?? []).map((value) => value.name));
  if (name === null) {
    return null;
  }
  const { series } = await client.get<{ series: RobotSeries[] | null }>(`/api/v1/robot/history?${seriesQuery([name], { seconds: batterySeconds })}`);
  return series?.[0] ?? null;
}
