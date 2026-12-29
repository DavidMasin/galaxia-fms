import type { DeviceChannel } from '@/api/types';
import { t } from '@/strings';

export function readingText(channel: Pick<DeviceChannel, 'type' | 'value' | 'unit'>): string {
  const { value, unit } = channel;
  if (value === null || value === undefined) {
    return '';
  }
  if (channel.type === 'digital') {
    return value === 1 || value === true ? t.devices.on : t.devices.off;
  }
  const text = typeof value === 'number' ? String(Math.round(value * 1000) / 1000) : typeof value === 'object' ? JSON.stringify(value) : String(value);
  return `${text} ${unit ?? ''}`.trim();
}

// How far a check of some devices is. A channel that failed is done too: somebody has looked at it.
export function checkProgress(channels: DeviceChannel[]): { left: number; failed: number } {
  return {
    left: channels.filter((channel) => channel.checking === 'waiting' || channel.checking === 'half').length,
    failed: channels.filter((channel) => channel.checking === 'failed').length,
  };
}
