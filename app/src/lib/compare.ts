// Two recordings laid over each other, from the start or from the moment a mode began in each.

import type { Recording, RobotSeries } from '@/api/types';
import { lasted } from '@/lib/programming';
import { t } from '@/strings';
import { r } from '@/strings/app-robot';

export type Align = 'start' | 'auto' | 'teleop';

const beganAt = (recording: Pick<Recording, 'modes'>, align: Align) => (
  align === 'start' ? 0 : (recording.modes ?? []).find(({ mode }) => mode === align)?.at ?? null
);

export const hasMode = (recording: Pick<Recording, 'modes'>, align: Align) => beganAt(recording, align) !== null;

// How far the second one's times have to move.
export function shiftOf(first: Pick<Recording, 'modes'>, second: Pick<Recording, 'modes'>, align: Align): number {
  return (beganAt(first, align) ?? 0) - (beganAt(second, align) ?? 0);
}

export const moved = (series: RobotSeries[], by: number): RobotSeries[] => (
  series.map((one) => ({ ...one, times: (one.times ?? []).map((at) => at + by) }))
);

export interface Difference { name: string; first: string; second: string }

// What the field knows of both, where they are not the same. The length is always there, as it is what people ask first.
export function differences(first: Recording, second: Recording): Difference[] {
  const volts = (value: number | null) => (value === null ? '–' : `${value.toFixed(1)} V`);
  const code = ({ code: one }: Recording) => (one?.version ? one.version + (one.changed ? '*' : '') : '–');
  const result = ({ result: one }: Recording) => (one === 'good' ? t.programming.good : one === 'bad' ? t.programming.bad : t.programming.notSaid);
  const looks = (one: Recording) => String((one.limits?.length ?? 0) + (one.alerts?.length ?? 0));
  const rows: Difference[] = [
    { name: t.programming.code, first: code(first), second: code(second) },
    { name: r.compare.batteryStart, first: volts(first.batteryStart), second: volts(second.batteryStart) },
    { name: r.compare.batteryLow, first: volts(first.batteryLow), second: volts(second.batteryLow) },
    { name: t.programming.how, first: result(first), second: result(second) },
    { name: r.compare.looks, first: looks(first), second: looks(second) },
  ];
  return [
    { name: t.programming.length, first: lasted(first.seconds), second: lasted(second.seconds) },
    ...rows.filter((row) => row.first !== row.second),
  ];
}
