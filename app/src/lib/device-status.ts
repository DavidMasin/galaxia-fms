import type { Tone } from '@/components/ui';
import type { DeviceSummary, HealthLevel } from '@/api/types';
import { t } from '@/strings';

export const healthTones: Record<HealthLevel, Tone> = { good: 'good', note: 'brand', warning: 'warn', problem: 'bad' };

export function deviceStatus(device: DeviceSummary): { text: string; tone: Tone } {
  if (device.state === 'pending') {
    return { text: t.devices.pending, tone: 'warn' };
  }
  if (device.state === 'blocked') {
    return { text: t.devices.blocked, tone: 'muted' };
  }
  if (!device.online) {
    return { text: t.devices.offline, tone: device.required ? 'bad' : 'muted' };
  }
  const bad = device.health.level === 'problem' || device.health.level === 'warning';
  return bad ? { text: t.devices.fault, tone: healthTones[device.health.level] } : { text: t.devices.online, tone: 'good' };
}
