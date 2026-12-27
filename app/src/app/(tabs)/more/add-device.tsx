// A new field device, from its first power to its place on the field.

import { router } from 'expo-router';
import { useState } from 'react';
import type { DeviceDetail, DeviceList } from '@/api/types';
import { Button, Empty, Field, List, Notice, Panel, Row, Screen, Section, Txt, useAction } from '@/components/ui';
import { useClient } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';

export default function AddDevice() {
  const client = useClient();
  const { run, busy, error: actionError } = useAction();
  const { data, error, reload } = useRequest<DeviceList>((c) => c.get('/api/v1/devices'), 'add-device', 1500);
  const [chosen, setChosen] = useState<DeviceDetail | null>(null);
  const [name, setName] = useState('');
  const [place, setPlace] = useState('');
  const waiting = (data?.devices ?? []).filter((device) => device.state === 'pending');
  const path = (device: DeviceDetail) => `/api/v1/devices/${encodeURIComponent(device.id)}`;
  if (chosen !== null) {
    return (
      <Screen id="addDevice.name">
        <Panel>
          <Txt variant="heading">{chosen.name || chosen.id}</Txt>
          <Txt variant="small" tone="muted">{chosen.board}</Txt>
          <Button title={t.devices.identify} icon="lamp" small busy={busy === 'identify'} onPress={() => run('identify', () => client.post(`${path(chosen)}/identify`))} testID="addDevice.identify" />
        </Panel>
        {actionError !== null && <Notice text={actionError} testID="addDevice.error" />}
        <Field label={t.devices.name} value={name} onChangeText={setName} testID="addDevice.name" />
        <Field label={t.addDevice.place} hint={t.addDevice.placeHint} value={place} onChangeText={setPlace} testID="addDevice.place" />
        <Button
          title={t.addDevice.save} kind="primary" busy={busy === 'save'} testID="addDevice.save"
          onPress={async () => {
            if (await run('save', () => client.request(path(chosen), { method: 'PATCH', body: { name: name.trim(), place: place.trim() } }))) {
              router.replace({ pathname: '/more/device/[id]', params: { id: chosen.id } });
            }
          }}
        />
      </Screen>
    );
  }
  return (
    <Screen id="addDevice" onRefresh={reload}>
      <Section title={t.addDevice.first}><Txt tone="muted">{t.addDevice.firstText}</Txt></Section>
      <Section title={t.addDevice.second}>
        {waiting.length === 0 ? <Empty text={error ?? t.addDevice.waiting} testID="addDevice.waiting" /> : (
          <List>
            {waiting.map((device) => (
              <Row
                key={device.id} title={device.name || device.id} icon="devices" iconTone="brand"
                detail={[device.id, device.board, device.channels.map((channel) => channel.name).join(', ')].filter(Boolean).join(' · ')}
                right={(
                  <Button
                    small kind="primary" title={t.addDevice.letIn} busy={busy === device.id} testID={`addDevice.${device.id}`}
                    onPress={async () => {
                      if (await run(device.id, () => client.post(`${path(device)}/approve`))) {
                        setName(device.name || device.id);
                        setPlace(device.place);
                        setChosen(device);
                      }
                    }}
                  />
                )}
              />
            ))}
          </List>
        )}
        {actionError !== null && <Notice text={actionError} testID="addDevice.error" />}
      </Section>
      <Section title={t.addDevice.third}><Txt tone="muted">{t.addDevice.thirdText}</Txt></Section>
      <Button
        title={t.addDevice.other} icon="web" testID="addDevice.web"
        onPress={() => router.push({ pathname: '/more/web', params: { path: '/setup/devices' } })}
      />
    </Screen>
  );
}
