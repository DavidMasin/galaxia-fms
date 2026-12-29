// The field's devices while no match runs: what a person can ask an output to do, and a sensor's words. Parts that move
// are not among them; the field refuses those here.

import type { FieldClient } from '@/api/client';
import type { Bench, BenchSensor } from '@/api/types';
import { ifThere } from '@/lib/programming';
import { t } from '@/strings';

export const loadBench = (client: FieldClient) => ifThere(() => client.get<Bench>('/api/v1/bench'));

export type OutputValue = boolean | number | string;
export interface OutputChoice { id: string; name: string; value: OutputValue }

// What is offered to press for an output of this type. None: it takes words, as a display and a sound do.
export function outputChoices(type: string): OutputChoice[] {
  switch (type) {
    case 'digital':
    case 'relay':
      return [{ id: 'on', name: t.devices.on, value: true }, { id: 'off', name: t.devices.off, value: false }];
    case 'pwm':
      return [0, 0.25, 0.5, 1].map((level) => ({ id: String(level * 100), name: `${level * 100}%`, value: level }));
    case 'led_strip':
      return [
        { id: 'green', name: t.bench.green, value: 'green' }, { id: 'red', name: t.bench.red, value: 'red' },
        { id: 'blink', name: t.bench.blink, value: 'blink blue' }, { id: 'rainbow', name: t.bench.rainbow, value: 'rainbow' },
        { id: 'off', name: t.devices.off, value: 'off' },
      ];
    default:
      return [];
  }
}

export function sensorDetail(sensor: BenchSensor): string {
  return [
    sensor.deviceName || sensor.device, sensor.safety ? t.devices.safety : '', sensor.online ? '' : t.devices.offline,
    sensor.count === null ? '' : t.bench.cameOn(sensor.count), sensor.lastOnSec === null ? '' : t.bench.onFor(seconds(sensor.lastOnSec)),
  ].filter(Boolean).join(', ');
}

export function seconds(value: number | null): string {
  return value === null ? '–' : `${value.toFixed(2)} s`;
}

export const triggerKey = ({ device, channel, off }: { device: string; channel: string; off: boolean }) => `${device}/${channel}/${off ? 'off' : 'on'}`;

// What the robot code asks of an output now, as it wrote it: on or off, a level, or words.
export function askedText(asks: unknown): string {
  if (asks === null || asks === undefined || asks === '') {
    return '';
  }
  return t.bench.robotAsks(typeof asks === 'boolean' ? (asks ? t.devices.on : t.devices.off) : String(asks));
}
