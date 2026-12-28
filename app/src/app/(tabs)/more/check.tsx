// Trying the field's devices by hand, with the phone in the other hand: press every button, look at every light.

import { useKeepAwake } from 'expo-keep-awake';
import { useEffect, useRef, useState } from 'react';
import { View } from 'react-native';
import type { DeviceChannel, DeviceList } from '@/api/types';
import { haptics } from '@/components/haptics';
import { Button, Empty, List, Notice, Panel, Row, Screen, Section, type Tone, Txt, useAction } from '@/components/ui';
import { checkProgress, readingText } from '@/lib/channel';
import { matchState } from '@/lib/clock';
import { useClient, useLive } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';
import { space } from '@/theme';

const words: Record<string, { text: string; tone: Tone }> = {
  waiting: { text: t.check.waiting, tone: 'muted' }, half: { text: t.check.half, tone: 'warn' },
  ok: { text: t.check.ok, tone: 'good' }, failed: { text: t.check.bad, tone: 'bad' },
};

export default function CheckDevices() {
  useKeepAwake();
  const client = useClient();
  const idle = ['pre', 'post'].includes(matchState(useLive('matchTime')));
  const { run, busy, error: actionError } = useAction();
  const { data, error, loading, reload } = useRequest<DeviceList>((c) => c.get('/api/v1/devices'), 'check', 700);
  const [began, setBegan] = useState(false);
  const devices = (data?.devices ?? []).filter((device) => device.state === 'approved' && device.online && !device.builtIn && device.channels.length > 0);
  const checking = devices.filter((device) => device.channels.some((channel) => channel.checking !== ''));
  const progress = checkProgress(checking.flatMap((device) => device.channels));

  // A press at the field is felt in the hand, so nobody has to look at the phone after each button.
  const left = useRef(progress.left);
  useEffect(() => {
    if (progress.left < left.current) {
      haptics.count();
    }
    left.current = progress.left;
  }, [progress.left]);

  const act = (name: string, action: () => Promise<unknown>) => run(name, async () => {
    await action();
    await reload();
  });
  const on = checking.length > 0;
  return (
    <Screen id="check" onRefresh={reload}>
      {actionError !== null && <Notice text={actionError} testID="check.error" />}
      {data !== undefined && error !== null && <Notice text={error} />}
      {!on && began && busy === null && <Notice tone="muted" text={t.check.ended} testID="check.ended" />}
      {devices.length === 0
        ? <Empty text={t.check.none} loading={loading && data === undefined} error={data ? null : error} onRetry={reload} />
        : on ? (
          <Panel>
            <Txt variant="title" tone={progress.left === 0 && progress.failed === 0 ? 'good' : 'normal'} testID="check.left">{t.check.left(progress.left)}</Txt>
            {progress.failed > 0 && <Txt tone="bad">{t.check.failed(progress.failed)}</Txt>}
            <Button
              title={t.check.end} kind={progress.left === 0 ? 'primary' : 'plain'} busy={busy === 'end'} testID="check.end"
              onPress={async () => {
                setBegan(false);
                await act('end', () => client.request('/api/v1/device-check', { method: 'DELETE' }));
              }}
            />
          </Panel>
        ) : (
          <Section note={idle ? undefined : t.jobs.notDuring}>
            <Txt tone="muted">{t.check.intro}</Txt>
            <Button
              title={t.check.start} kind="primary" disabled={!idle} busy={busy === 'start'} testID="check.start"
              onPress={async () => {
                if (await act('start', () => client.post('/api/v1/device-check', { devices: devices.map((device) => device.id) }))) {
                  setBegan(true);
                }
              }}
            />
          </Section>
        )}
      {checking.map((device) => (
        <Section key={device.id} title={[device.name || device.id, device.place].filter(Boolean).join(', ')}>
          <List>
            {device.channels.map((channel) => (
              <Line
                idle={idle}
                key={channel.id} channel={channel} busy={busy === `${device.id}.${channel.id}`} testID={`check.${device.id}.${channel.id}`}
                act={(end, body) => act(`${device.id}.${channel.id}`, () => client.post(
                  `/api/v1/devices/${encodeURIComponent(device.id)}/channels/${encodeURIComponent(channel.id)}/${end}`, body,
                ))}
              />
            ))}
          </List>
        </Section>
      ))}
    </Screen>
  );
}

function Line({ channel, idle, busy, act, testID }: {
  channel: DeviceChannel; idle: boolean; busy: boolean; testID: string; act: (end: string, body?: unknown) => void;
}) {
  const done = channel.checking === 'ok' || channel.checking === 'failed';
  const word = words[channel.checking] ?? words.waiting;
  // The field sees by itself that an input changed. What an output did, only a person can say.
  const asks = channel.dir === 'out' && !channel.moving;
  return (
    <View>
      <Row
        title={channel.name} value={word.text} valueTone={word.tone} testID={testID}
        detail={channel.dir === 'in' ? [done ? '' : t.check.press, readingText(channel)].filter(Boolean).join(' · ')
          : channel.moving ? t.jobs.moves : channel.job?.text}
      />
      {(asks || channel.moving) && (
        <View style={{ flexDirection: 'row', flexWrap: 'wrap', gap: space.s, paddingHorizontal: space.l, paddingBottom: space.m }}>
          {asks && <Button small title={t.check.show} icon="lamp" busy={busy} disabled={!idle} onPress={() => act('show')} testID={`${testID}.show`} />}
          <Button small title={t.jobs.worked} disabled={busy} onPress={() => act('checked', { ok: true })} testID={`${testID}.worked`} />
          <Button small title={t.jobs.failed} disabled={busy} onPress={() => act('checked', { ok: false })} testID={`${testID}.failed`} />
        </View>
      )}
    </View>
  );
}
