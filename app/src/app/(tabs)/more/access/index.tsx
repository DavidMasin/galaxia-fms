// Who can reach what: people by their accounts, and computers and phones by what the field lets through for them.

import { router } from 'expo-router';
import { View } from 'react-native';
import type { AccessDevice } from '@/api/types';
import { Button, Empty, List, Notice, Panel, Row, Screen, Section, Txt, useAction } from '@/components/ui';
import { deviceName, inOrder, loadAccess, short } from '@/lib/access';
import { ago, sentence } from '@/lib/words';
import { useAsk } from '@/store/dialog';
import { useClient } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';
import { space } from '@/theme';

export default function AccessScreen() {
  const client = useClient();
  const ask = useAsk();
  const { run, busy, error: actionError } = useAction();
  const { data, error, loading, reload } = useRequest(loadAccess, 'access', 5000);
  if (data == null) {
    return (
      <Screen id="access" onRefresh={reload}>
        <Empty text={t.access.older} loading={data === undefined && loading} error={data === null ? null : error} onRetry={reload} testID="access.older" />
      </Screen>
    );
  }
  const { network } = data;
  const devices = inOrder(network?.devices ?? []);
  const asking = network?.asking ?? [];
  const answer = (key: string, letIn: boolean) => run(key, async () => {
    await client.post(`/api/v1/access/asking/${encodeURIComponent(key)}`, { letIn });
    await reload();
  });
  const row = (device: AccessDevice) => (
    <Row
      key={device.mac} title={short(deviceName(device))} icon={device.kind === 'phone' ? 'radio' : 'computer'}
      detail={[device.ip, short(device.person ?? ''), device.fixed ? t.access.fixed : device.changed ? t.access.changed : ''].filter(Boolean).join(', ')}
      value={device.ip !== '' && device.ip === data.address ? t.access.thisPhone : ''} testID={`access.device.${device.mac}`}
      onPress={() => router.push({ pathname: '/more/access/[mac]', params: { mac: device.mac } })}
    />
  );
  const here = devices.filter((device) => device.online);
  const away = devices.filter((device) => !device.online);
  return (
    <Screen id="access" onRefresh={reload}>
      {error !== null && <Notice text={error} />}
      {actionError !== null && <Notice text={actionError} testID="access.error" />}
      {!data.signInRequired && <Notice tone="warn" title={t.access.openTitle} text={t.access.open} testID="access.open" />}
      {(network?.problems ?? []).map((problem) => <Notice key={problem} tone="warn" text={sentence(problem)} />)}
      {asking.length > 0 && (
        <Section title={t.access.asking} note={t.access.askingNote}>
          {asking.map((one) => {
            const name = short(one.name || one.address || one.key);
            return (
              <Panel key={one.key} testID={`access.asking.${one.key}`}>
                <Txt variant="heading">{name}</Txt>
                <Txt variant="small" tone="muted">{one.address ?? ''}</Txt>
                {one.code ? <Txt>{t.access.code(short(one.code))}</Txt> : null}
                <View style={{ flexDirection: 'row', flexWrap: 'wrap', gap: space.m }}>
                  <Button
                    small kind="primary" title={t.access.letIn} busy={busy === one.key} testID={`access.asking.${one.key}.yes`}
                    onPress={() => ask({
                      title: t.access.letInAsk(name), text: t.access.letInText, points: one.code ? [t.access.code(short(one.code))] : undefined,
                      confirm: t.access.letIn, onConfirm: () => answer(one.key, true),
                    })}
                  />
                  <Button
                    small title={t.access.notNow} disabled={busy === one.key} testID={`access.asking.${one.key}.no`}
                    onPress={() => ask({ title: t.access.refuseAsk(name), confirm: t.access.notNow, danger: true, onConfirm: () => answer(one.key, false) })}
                  />
                </View>
              </Panel>
            );
          })}
        </Section>
      )}
      <Section title={t.access.devices} note={network?.simulated ? t.access.simulated : undefined}>
        {network == null
          ? <Notice tone="warn" text={data.devicesError ? sentence(data.devicesError) : t.access.noNetwork} testID="access.noNetwork" />
          : devices.length === 0 ? <Empty text={t.access.noDevices} /> : here.length > 0 && <List>{here.map(row)}</List>}
      </Section>
      {away.length > 0 && <Section title={t.access.away}><List>{away.map(row)}</List></Section>}
      <Section title={t.access.people}>
        <List>
          {(data.people ?? []).map((person) => (
            <Row
              key={person.id} title={short(person.name || person.username)} icon="person" testID={`access.person.${person.username}`}
              detail={person.role === 'admin' ? t.access.everything
                : data.columns.filter((column) => person.permissions.includes(column.id)).map((column) => column.name).join(', ')}
              value={person.disabled ? t.accounts.off : person.roleName} valueTone={person.disabled ? 'warn' : 'muted'}
              onPress={() => router.push({ pathname: '/more/accounts/[id]', params: { id: person.id } })}
            />
          ))}
        </List>
      </Section>
      {(data.programs ?? []).length > 0 && (
        <Section title={t.access.programs} note={t.access.programsNote}>
          <List>
            {data.programs!.map((program) => (
              <Row key={program.id} title={short(program.name)} icon="key" detail={ago(program.lastUsedAt ?? undefined)} value={program.roleName} />
            ))}
          </List>
        </Section>
      )}
      {(data.notes ?? []).length > 0 && (
        <Section title={t.access.know}>
          <Panel>{data.notes!.map((note) => <Txt key={note.text} variant="small" tone="muted">{note.text}</Txt>)}</Panel>
        </Section>
      )}
    </Screen>
  );
}
