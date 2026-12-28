// What one computer or phone on the field's network reaches, and the choice of it. The field refuses what would lock
// somebody out or take away what the field needs; its own words are shown then.

import { Stack, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import type { AccessReach } from '@/api/types';
import { Button, Choices, Empty, Field, List, Notice, Panel, Row, Screen, Section, type Tone, Txt, useAction } from '@/components/ui';
import { HowLong } from '@/components/how-long';
import { choicesFor, deviceName, loadAccess, opensWithoutSignIn, otherComputers, reachOf, short, showsOpenedBy } from '@/lib/access';
import { sentence } from '@/lib/words';
import { useAsk } from '@/store/dialog';
import { useClient } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';

// Never the green of something that is safe: a "no" that has a hole is not one, and "open" is nobody's choice.
const tone = (reach: AccessReach): Tone => (reach.limit || reach.level === 'open' ? 'warn' : reach.level === 'no' ? 'muted' : 'normal');

export default function AccessDeviceScreen() {
  const { mac } = useLocalSearchParams<{ mac: string }>();
  const client = useClient();
  const ask = useAsk();
  const { run, busy, error: actionError } = useAction();
  const [where, setWhere] = useState('');
  const [name, setName] = useState<string | null>(null);
  const { data, error, loading, reload } = useRequest(loadAccess, 'access', 5000);
  const device = (data?.network?.devices ?? []).find((candidate) => candidate.mac === mac);
  if (data == null || device === undefined) {
    return (
      <Screen id="accessDevice" onRefresh={reload}>
        <Empty
          text={data === null ? t.access.older : t.access.gone} loading={loading && data === undefined} error={data === undefined ? error : null}
          onRetry={reload}
        />
      </Screen>
    );
  }
  const title = short(deviceName(device));
  const isMe = device.ip !== '' && device.ip === data.address;
  const things = data.network?.things ?? [];
  // What the field said is shown where the finger was, as the screen is longer than the phone.
  const refused = (what: string) => (
    actionError !== null && where === what && <Notice text={actionError} testID="accessDevice.error" />
  );
  const change = (what: string, body: unknown) => run(what, async () => {
    setWhere(what);
    await client.request(`/api/v1/access/devices/${encodeURIComponent(mac)}`, { method: 'PATCH', body });
    await reload();
  });
  // Closing asks first, and says who it is closed to.
  const choose = (what: string, about: string, choice: string, closes: boolean | undefined, text: string | undefined, body: unknown) => {
    if (!closes) {
      change(what, body);
      return;
    }
    ask({
      title: t.access.sure(about, title), text, danger: true, confirm: choice,
      points: what === 'computers' ? [t.access.othersLose] : [t.access.loses(device.person ? `${short(device.person)} (${title})` : title), ...(isMe ? [t.access.losesHere] : [])],
      onConfirm: () => change(what, body),
    });
  };
  // The field knows a device only by its network address, and that can be copied.
  const open = (what: string, about: string, choice: string, _closes: boolean | undefined, _text: string | undefined, body: unknown) => {
    const limit = reachOf(device, what)?.limit;
    ask({
      title: t.access.sure(about, title), text: t.access.opens, points: limit ? [sentence(limit)] : undefined, confirm: choice,
      onConfirm: () => change(what, body),
    });
  };
  // The computer keeps the others out itself, so this also says what is still to be done on it.
  const openedBy = () => {
    const opened = device.openedBy!;
    const from = opened.from ?? [];
    const choice = reachOf(device, 'computers')?.choice ?? '';
    return (
      <>
        {choice !== '' && !opened.guarded && <Notice tone="warn" text={[opened.why, opened.setup].filter(Boolean).map(sentence).join(' ')} testID="accessDevice.setup" />}
        {(opened.tried ?? []).filter((tried) => tried.in !== tried.should).map((tried) => (
          <Notice key={tried.name} tone="warn" text={(tried.in ? t.access.triedIn : t.access.triedOut)(short(tried.name))} />
        ))}
        {choice === 'chosen' && (
          <Section title={t.access.chosen}>
            <List>
              {otherComputers(data.network?.devices ?? [], device).map((other) => {
                const on = from.includes(other.mac);
                return (
                  <Row
                    key={other.mac} title={short(deviceName(other))} detail={other.ip} icon={on ? 'check' : 'circle'} iconTone={on ? 'brand' : 'muted'}
                    value={on ? t.yes : t.no} chevron={false} testID={`accessDevice.from.${other.mac}`}
                    onPress={busy !== null ? undefined : () => change('computers', {
                      computersFrom: on ? from.filter((one) => one !== other.mac) : [...from, other.mac],
                    })}
                  />
                );
              })}
            </List>
          </Section>
        )}
        {opened.guarded && (
          <Button
            small title={t.access.unguard} busy={busy === 'computers'} testID="accessDevice.unguard"
            onPress={() => ask({
              title: t.access.unguardAsk(title), text: t.access.unguardText, confirm: t.access.unguard, danger: true,
              onConfirm: () => run('computers', async () => {
                setWhere('computers');
                await client.post(`/api/v1/access/asking/${encodeURIComponent(opened.key)}`, { letIn: false });
                await reload();
              }),
            })}
          />
        )}
      </>
    );
  };
  return (
    <Screen id="accessDevice" onRefresh={reload}>
      <Stack.Screen options={{ title }} />
      <Panel>
        <Txt variant="heading">{title}</Txt>
        <Txt variant="small" tone="muted">{[device.ip, device.mac, short(device.vendor ?? ''), device.detail === device.ip ? '' : short(device.detail ?? '')].filter(Boolean).join(' · ')}</Txt>
        {device.can ? <Txt variant="small">{sentence(device.can)}</Txt> : null}
        {device.person ? <Txt>{short(device.person)}</Txt> : null}
        {(device.keptOutBy ?? []).length > 0 && <Txt variant="small">{t.access.keptOut(device.keptOutBy!.map((one) => short(one)).join(', '))}</Txt>}
        {isMe && <Txt tone="brand">{t.access.thisPhone}</Txt>}
        {!device.online && <Txt variant="small" tone="muted">{t.access.offline}</Txt>}
      </Panel>
      {error !== null && <Notice text={error} />}
      {device.fixed ? <Notice tone="muted" title={t.access.fixed} text={sentence(device.fixed)} testID="accessDevice.fixed" /> : null}
      {device.needed ? <Notice tone="muted" text={sentence(device.needed)} testID="accessDevice.needed" /> : null}
      <Section title={t.access.reaches}>
        <List>
          {things.map((thing) => {
            const reach = reachOf(device, thing.id);
            return reach !== undefined && (
              <Row
                key={thing.id} title={thing.name} value={t.access.levels[reach.level] ?? reach.level} valueTone={tone(reach)}
                detail={[reach.text, sentence(reach.limit ?? '')].filter(Boolean).join('\n')} testID={`accessDevice.${thing.id}`}
              />
            );
          })}
        </List>
      </Section>
      {!device.fixed && (data.network?.presets ?? []).length > 0 && (
        <Section title={t.access.preset}>
          {refused('preset')}
          <List>
            {data.network!.presets!.filter((preset) => !(device.needed && preset.closes)).map((preset) => (
              <Row
                key={preset.id} title={preset.name} detail={preset.text} testID={`accessDevice.preset.${preset.id}`}
                onPress={busy !== null ? undefined : () => choose('preset', preset.name, preset.name, preset.closes, preset.text, { preset: preset.id })}
              />
            ))}
          </List>
        </Section>
      )}
      {things.some((thing) => choicesFor(device, thing).length > 0) && <Txt variant="title" accessibilityRole="header">{t.access.single}</Txt>}
      {things.map((thing) => {
        const choices = thing.id === 'computers' && !showsOpenedBy(device) ? [] : choicesFor(device, thing);
        return choices.length > 0 && (
          <Section key={thing.id} title={thing.name}>
            {refused(thing.id)}
            <Choices
              label={thing.name} disabled={busy !== null} selected={reachOf(device, thing.id)?.choice ?? ''} testID={`accessDevice.choose.${thing.id}`}
              choices={choices.map((choice) => ({ id: choice.value, name: choice.name }))}
              onSelect={(value) => {
                const choice = choices.find((candidate) => candidate.value === value)!;
                if (value !== (reachOf(device, thing.id)?.choice ?? '')) {
                  (opensWithoutSignIn(thing.id, value) ? open : choose)(thing.id, thing.name, choice.name, choice.closes, undefined, { things: { [thing.id]: value } });
                }
              }}
            />
            {thing.id === 'computers' && openedBy()}
          </Section>
        );
      })}
      {!device.fixed && device.endsAt !== undefined && (
        <>
          {refused('ends')}
          <HowLong
            endsAt={device.endsAt} note={t.ends.device} disabled={busy !== null} testID="accessDevice.ends"
            onSelect={(ends) => change('ends', { ends })}
          />
        </>
      )}
      {!device.fixed && (
        <Section>
          {refused('name')}
          {refused('signOut')}
          <Field label={t.access.name} value={name ?? device.name} onChangeText={setName} maxLength={40} testID="accessDevice.name" />
          <Button
            title={t.save} disabled={name === null || name.trim() === device.name} busy={busy === 'name'} testID="accessDevice.save"
            onPress={async () => {
              if (await change('name', { name: (name ?? '').trim() })) {
                setName(null);
              }
            }}
          />
          {data.network?.signInPage && (device.person || device.wifiOnly) ? (
            <Button
              title={t.access.signOut} kind="danger" busy={busy === 'signOut'} testID="accessDevice.signOut"
              onPress={() => ask({
                title: t.access.signOutAsk(title), text: t.access.signOutText, confirm: t.access.signOut, danger: true,
                points: isMe ? [t.access.losesHere] : undefined, onConfirm: () => change('signOut', { signOut: true }),
              })}
            />
          ) : null}
        </Section>
      )}
    </Screen>
  );
}
