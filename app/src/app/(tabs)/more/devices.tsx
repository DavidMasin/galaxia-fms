import { router } from 'expo-router';
import type { DeviceInfo } from '@/api/types';
import { Button, Empty, List, Notice, Row, Screen, Section, type Tone } from '@/components/ui';
import { ago } from '@/lib/words';
import { useMay } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';

export interface DevicesState { devices: DeviceInfo[] }

export function deviceStatus(device: DeviceInfo): { text: string; tone: Tone } {
  if (device.state === 'pending') {
    return { text: t.devices.pending, tone: 'warn' };
  }
  if (device.state === 'blocked') {
    return { text: t.devices.blocked, tone: 'muted' };
  }
  if ((device.faults?.length ?? 0) > 0) {
    return { text: t.devices.fault, tone: 'bad' };
  }
  return device.online ? { text: t.devices.online, tone: 'good' } : { text: t.devices.offline, tone: device.required ? 'bad' : 'muted' };
}

export default function Devices() {
  const mayDevices = useMay('devices');
  const { data, error, loading, reload } = useRequest<DevicesState>((c) => c.get('/setup/devices/state'), 'devices', 3000);
  const devices = data?.devices ?? [];
  const groups = [
    { title: t.devices.new, devices: devices.filter((device) => device.state === 'pending') },
    { title: t.devices.field, devices: devices.filter((device) => device.state !== 'pending') },
  ].filter((group) => group.devices.length > 0);
  return (
    <Screen id="devices" onRefresh={reload}>
      {data !== undefined && error !== null && <Notice text={error} />}
      {groups.length === 0 && <Empty text={t.devices.none} loading={loading && data === undefined} error={data ? null : error} onRetry={reload} />}
      {groups.map((group) => (
        <Section key={group.title} title={group.title}>
          <List>
            {group.devices.map((device) => {
              const status = deviceStatus(device);
              return (
                <Row
                  key={device.id} testID={`device.${device.id}`} title={device.name || device.id} icon="devices"
                  iconTone={status.tone} value={status.text} valueTone={status.tone}
                  detail={device.online ? (device.manifest?.board ?? device.id) : t.devices.seen(ago(device.lastSeen))}
                  onPress={() => router.push({ pathname: '/more/device/[id]', params: { id: device.id } })}
                />
              );
            })}
          </List>
        </Section>
      ))}
      {mayDevices && (
        <Button
          title={t.devices.add} icon="plus" testID="devices.add"
          onPress={() => router.push({ pathname: '/more/web', params: { path: '/setup/devices', title: t.devices.add } })}
        />
      )}
    </Screen>
  );
}
