// What the side screen shows on this phone: some of the robot's values, and some of the field's sensors.

import { Stack } from 'expo-router';
import { useEffect, useState } from 'react';
import type { DeviceList, RobotNow, RobotValue } from '@/api/types';
import { Empty, Field, List, Notice, Row, Screen, Section } from '@/components/ui';
import { readingText } from '@/lib/channel';
import { ifThere, splitName, valueText } from '@/lib/programming';
import { mostChosen, readChosen, robotItem, sensorItem } from '@/lib/side-screen';
import { useSession } from '@/store/session';
import { readSide, writeSide } from '@/store/storage';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';
import { r } from '@/strings/app-robot';

const listed = 60;

export default function Choose() {
  const { field } = useSession();
  const id = field?.id ?? '';
  const [search, setSearch] = useState('');
  const [kept, setKept] = useState<string | null | undefined>(undefined);
  useEffect(() => {
    readSide(id).catch(() => null).then(setKept);
  }, [id]);
  const pins = useRequest(async (client) => (await client.get<RobotNow & { pins?: string[] | null }>('/api/v1/robot')).pins ?? [], 'side-pins');
  const words = search.trim();
  const values = useRequest<{ total: number; values: RobotValue[] | null }>(
    (client) => client.get(`/api/v1/robot/values?limit=${listed}&search=${encodeURIComponent(words)}`), `side-values-${words}`, 2000,
  );
  const devices = useRequest((client) => ifThere(() => client.get<DeviceList>('/api/v1/devices')), 'side-devices', 3000);
  if (kept === undefined || pins.data === undefined) {
    return (
      <Screen id="choose">
        <Stack.Screen options={{ title: r.side.chooseTitle }} />
        <Empty text="" loading={pins.error === null} error={pins.error} onRetry={pins.reload} />
      </Screen>
    );
  }
  const chosen = readChosen(kept, pins.data);
  const full = chosen.length >= mostChosen;
  const turn = (item: string) => {
    const next = JSON.stringify(chosen.includes(item) ? chosen.filter((one) => one !== item) : [...chosen, item]);
    setKept(next);
    writeSide(id, next).catch(() => undefined);
  };
  const row = (item: string, title: string, detail: string, value: string) => {
    const on = chosen.includes(item);
    return (
      <Row
        key={item} title={title} detail={detail} value={value} icon={on ? 'check' : 'circle'} iconTone={on ? 'brand' : 'muted'} chevron={false}
        testID={`choose.${item}`} onPress={on || !full ? () => turn(item) : undefined}
      />
    );
  };
  const sensors = (devices.data?.devices ?? []).filter((device) => device.state !== 'pending').flatMap((device) => (
    device.channels.filter(({ dir }) => dir === 'in').map((channel) => ({ device, channel, item: sensorItem(device.id, channel.id) }))
  ));
  const nameOf = (item: string) => {
    const sensor = sensors.find((one) => one.item === item);
    if (sensor !== undefined) {
      return { title: sensor.channel.name || sensor.channel.id, detail: sensor.device.name || sensor.device.id };
    }
    const { last, folder } = splitName(item.slice(item.indexOf(':') + 1));
    return { title: last, detail: folder };
  };
  const found = values.data?.values ?? [];
  return (
    <Screen id="choose">
      <Stack.Screen options={{ title: r.side.chooseTitle }} />
      <Section title={r.side.chosen} note={full ? r.side.full(mostChosen) : r.side.chooseNote(mostChosen)}>
        {chosen.length === 0 ? <Empty text={r.side.nothing} /> : (
          <List>
            {chosen.map((item) => {
              const { title, detail } = nameOf(item);
              return (
                <Row
                  key={item} title={title} detail={detail} value={t.remove} icon="check" iconTone="brand" chevron={false} testID={`chosen.${item}`}
                  onPress={() => turn(item)}
                />
              );
            })}
          </List>
        )}
      </Section>
      <Section title={r.side.robotValues} note={(values.data?.total ?? 0) > found.length ? t.programming.more(found.length) : undefined}>
        <Field
          label={t.programming.find} hint={t.programming.findHint} value={search} onChangeText={setSearch} testID="choose.search"
          autoCapitalize="none" autoCorrect={false} spellCheck={false}
        />
        {values.data !== undefined && values.error !== null && <Notice text={values.error} />}
        {found.length === 0
          ? <Empty text={words === '' ? t.programming.oldText : t.programming.noValues} loading={values.loading && values.data === undefined} error={values.data ? null : values.error} onRetry={values.reload} />
          : <List>{found.map((value) => row(robotItem(value.name), splitName(value.name).last, splitName(value.name).folder, valueText(value)))}</List>}
      </Section>
      {sensors.length > 0 && (
        <Section title={r.side.sensors}>
          <List>
            {sensors.map(({ device, channel, item }) => row(
              item, channel.name || channel.id, [device.name || device.id, device.online ? '' : t.devices.offline].filter(Boolean).join(', '),
              device.online ? readingText(channel) : t.programming.notKnown,
            ))}
          </List>
        </Section>
      )}
    </Screen>
  );
}
