import { router, Stack, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { View } from 'react-native';
import type { DeviceDetail, DeviceInfo } from '@/api/types';
import { Button, Choices, Empty, Field, List, Notice, Panel, Pill, Row, Screen, Section, Txt, useAction } from '@/components/ui';
import { readingText } from '@/lib/channel';
import { matchState } from '@/lib/clock';
import { deviceStatus, healthTones } from '@/lib/device-status';
import { ago, sentence } from '@/lib/words';
import { useAsk } from '@/store/dialog';
import { useClient, useLive, useMay } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';
import { space } from '@/theme';

interface DevicesState { devices: DeviceInfo[] }

export default function DeviceScreen() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const client = useClient();
  const ask = useAsk();
  const mayDevices = useMay('devices');
  const time = useLive('matchTime');
  const { run, busy, error: actionError } = useAction();
  const [name, setName] = useState<string | null>(null);
  const { data, error, loading, reload } = useRequest<DevicesState>((c) => c.get('/setup/devices/state'), 'devices', 1500);
  const summary = useRequest<{ device: DeviceDetail }>(
    (c) => c.get(`/api/v1/devices/${encodeURIComponent(id)}`), `device-${id}`, 1500,
  ).data?.device;
  const device = data?.devices.find((candidate) => candidate.id === id);
  if (device === undefined || summary === undefined) {
    return (
      <Screen id="device">
        <Empty text={t.devices.gone} loading={loading || (device !== undefined && error === null)} error={data ? null : error} onRetry={reload} />
      </Screen>
    );
  }
  const status = deviceStatus(summary);
  const idle = ['pre', 'post'].includes(matchState(time));
  const path = `/setup/devices/${encodeURIComponent(device.id)}`;
  const act = (action: string, body: unknown = {}) => run(action, async () => {
    await client.post(`${path}/${action}`, body);
    await reload();
  });
  const parts = [
    { title: t.devices.inputs, channels: summary.channels.filter((channel) => channel.dir === 'in') },
    { title: t.devices.outputs, channels: summary.channels.filter((channel) => channel.dir === 'out') },
  ];
  return (
    <Screen id="device" onRefresh={reload}>
      <Stack.Screen options={{ title: device.name || device.id }} />
      <Panel>
        <View style={{ flexDirection: 'row', alignItems: 'center', gap: space.m }}>
          <View style={{ flex: 1 }}>
            <Txt variant="title">{device.name || device.id}</Txt>
            <Txt variant="small" tone="muted">{[device.id, summary.place].filter(Boolean).join(' · ')}</Txt>
          </View>
          <Pill text={status.text} tone={status.tone} />
        </View>
        {device.notes !== '' && <Txt variant="small">{device.notes}</Txt>}
      </Panel>
      {actionError !== null && <Notice text={actionError} />}
      {device.stopBound && <Notice tone="warn" text={t.devices.stopBound} />}
      {summary.health.items.map((item) => (
        <Notice key={item.code + item.text} tone={healthTones[item.level]} title={sentence(item.text)} text={item.fix ?? ''} />
      ))}
      {mayDevices && (
        <Section>
          {device.state === 'pending' && (
            <Button title={t.devices.approve} kind="primary" busy={busy === 'approve'} onPress={() => act('approve')} testID="device.approve" />
          )}
          {device.state !== 'pending' && (
            <Button title={t.devices.identify} icon="lamp" busy={busy === 'identify'} disabled={!device.online} onPress={() => act('identify')} testID="device.identify" />
          )}
          {(device.faults?.length ?? 0) > 0 && (
            <Button title={t.home.clearFaults} busy={busy === 'clear_faults'} onPress={() => act('clear_faults')} testID="device.clearFaults" />
          )}
        </Section>
      )}
      <List>
        <Row title={t.devices.lastSeen} value={device.online ? t.devices.now : ago(device.lastSeen)} />
        {device.manifest?.board !== undefined && <Row title={t.devices.board} value={device.manifest.board} />}
        {device.manifest?.fw !== undefined && <Row title={t.devices.firmware} value={device.manifest.fw} />}
        {device.status?.ip !== undefined && <Row title={t.connect.address} value={device.status.ip} />}
        {device.status?.rssi !== undefined && (
          <Row title={t.station.signal} value={`${device.status.rssi} dBm`} valueTone={device.status.rssi < -75 ? 'warn' : 'muted'} />
        )}
        {device.status?.batt !== undefined && (
          <Row title={t.station.battery} value={`${device.status.batt}%`} valueTone={device.status.batt < 20 ? 'bad' : 'muted'} />
        )}
        {device.status?.update !== undefined && <Row title={t.devices.update} value={device.status.update} />}
      </List>
      {parts.map(({ title, channels }) => channels.length > 0 && (
        <Section key={title} title={title}>
          <List>
            {channels.map((channel) => (
              <Row
                key={channel.id} title={channel.name || channel.id} testID={`device.channel.${channel.id}`}
                detail={[channel.safety ? t.devices.safety : '', channel.job === null ? t.jobs.nothing : sentence(channel.job.text)].filter(Boolean).join('. ')}
                value={channel.dir === 'in' ? readingText(channel) : ''} valueTone="normal"
                onPress={device.state === 'pending' ? undefined : () => router.push({ pathname: '/more/channel', params: { device: device.id, channel: channel.id } })}
              />
            ))}
          </List>
        </Section>
      ))}
      {mayDevices && device.state !== 'pending' && (
        <Section title={t.devices.settings}>
          <Field label={t.devices.name} value={name ?? device.name} onChangeText={setName} testID="device.name" />
          {name !== null && name !== device.name && (
            <Button
              title={t.save} kind="primary" busy={busy === 'settings'} testID="device.save"
              onPress={async () => {
                if (await act('settings', { name })) {
                  setName(null);
                }
              }}
            />
          )}
          <Choices
            label={t.devices.required} selected={device.required ? 'yes' : 'no'} testID="device.required"
            choices={[{ id: 'yes', name: t.devices.required }, { id: 'no', name: t.devices.optional }]}
            onSelect={(choice) => act('settings', { required: choice === 'yes' })}
          />
          <Button
            title={t.devices.restart} disabled={!device.online || !idle} busy={busy === 'reboot'} testID="device.restart"
            onPress={() => ask({
              title: t.devices.restartAsk(device.name || device.id), text: device.stopBound ? t.devices.restartStop : undefined,
              confirm: t.devices.restart, onConfirm: () => act('reboot'),
            })}
          />
          <Button
            title={device.state === 'blocked' ? t.devices.unblock : t.devices.block} kind={device.state === 'blocked' ? 'plain' : 'danger'}
            onPress={() => (device.state === 'blocked' ? act('unblock') : ask({
              title: t.devices.blockAsk(device.name || device.id), text: t.devices.blockText, confirm: t.devices.block,
              danger: true, onConfirm: () => act('block'),
            }))}
          />
          <Button
            title={t.devices.delete} kind="danger" busy={busy === 'delete'} testID="device.delete"
            onPress={() => ask({
              title: t.devices.deleteAsk(device.name || device.id), text: t.devices.deleteText, confirm: t.devices.delete,
              danger: true, hold: t.hold,
              onConfirm: async () => {
                if (await run('delete', () => client.post(`${path}/delete`))) {
                  router.back();
                }
              },
            })}
          />
        </Section>
      )}
    </Screen>
  );
}
