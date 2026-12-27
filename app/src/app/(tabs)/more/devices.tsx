import { router } from 'expo-router';
import type { DeviceList } from '@/api/types';
import { Motion } from '@/components/motion';
import { Button, Empty, List, Notice, Row, Screen, Section } from '@/components/ui';
import { deviceStatus } from '@/lib/device-status';
import { ago } from '@/lib/words';
import { useMay } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';

export default function Devices() {
  const mayDevices = useMay('devices');
  const { data, error, loading, reload } = useRequest<DeviceList>((c) => c.get('/api/v1/devices'), 'device-list', 3000);
  const devices = data?.devices ?? [];
  const groups = [
    { title: t.devices.new, devices: devices.filter((device) => device.state === 'pending') },
    { title: t.devices.field, devices: devices.filter((device) => device.state !== 'pending') },
  ].filter((group) => group.devices.length > 0);
  return (
    <Screen id="devices" onRefresh={reload}>
      {data !== undefined && error !== null && <Notice text={error} />}
      {data !== undefined && <Motion motion={data.motion} onChange={reload} />}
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
                  detail={device.health.items[0]?.text ?? (device.online ? (device.place || device.board || device.id) : t.devices.seen(ago(device.lastSeen ?? '')))}
                  onPress={() => router.push({ pathname: '/more/device/[id]', params: { id: device.id } })}
                />
              );
            })}
          </List>
        </Section>
      ))}
      {mayDevices && devices.some((device) => device.state === 'approved') && (
        <List>
          <Row title={t.titles.more.check} detail={t.check.detail} icon="check" testID="devices.check" onPress={() => router.push('/more/check')} />
        </List>
      )}
      {mayDevices && (
        <Button
          title={t.devices.add} icon="plus" testID="devices.add"
          onPress={() => router.push('/more/add-device')}
        />
      )}
    </Screen>
  );
}
