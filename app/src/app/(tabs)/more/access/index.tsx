// Who can reach what: people by their accounts, and computers and phones by what the field lets through for them.

import { router } from 'expo-router';
import type { AccessDevice } from '@/api/types';
import { Button, Empty, List, Notice, Panel, Row, Screen, Section, Txt, useAction } from '@/components/ui';
import { deviceName, inOrder, loadAccess, moment, short } from '@/lib/access';
import { loadComputers, onlyHere } from '@/lib/programming';
import { ago, sentence } from '@/lib/words';
import { useAsk } from '@/store/dialog';
import { useClient, useMay } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';

export default function AccessScreen() {
  const client = useClient();
  const ask = useAsk();
  const { run, busy, error: actionError } = useAction();
  const mayLetIn = useMay('let_in');
  // Both before anything is shown, so that no computer is under the finger and then gone. The list of new computers may
  // fail alone: then this page is as it was before there was one.
  const { data: both, error, loading, reload } = useRequest(async (c) => {
    const [access, computers] = await Promise.all([loadAccess(c), mayLetIn ? loadComputers(c).catch(() => null) : null]);
    return { access, computers };
  }, `access-${mayLetIn}`, 5000);
  const data = both?.access;
  if (data == null) {
    return (
      <Screen id="access" onRefresh={reload}>
        <Empty text={t.access.older} loading={data === undefined && loading} error={data === null ? null : error} onRetry={reload} testID="access.older" />
      </Screen>
    );
  }
  const { network } = data;
  const devices = inOrder(network?.devices ?? []);
  const asking = onlyHere(network?.asking ?? [], both?.computers ?? null);
  const fresh = both?.computers?.waiting?.length ?? 0;
  const stations = network?.stations ?? [];
  const answer = (key: string, letIn: boolean) => run(key, async () => {
    await client.post(`/api/v1/access/asking/${encodeURIComponent(key)}`, { letIn });
    await reload();
  });
  const row = (device: AccessDevice) => (
    <Row
      key={device.mac} title={short(deviceName(device))} icon={device.kind === 'phone' ? 'radio' : 'computer'}
      detail={[device.ip, short(device.person ?? ''), device.endsAt ? t.ends.until(moment(device.endsAt)) : device.changed ? t.access.changed : ''].filter(Boolean).join(', ')}
      value={device.ip !== '' && device.ip === data.address ? t.access.thisPhone : ''} testID={`access.device.${device.mac}`}
      onPress={() => router.push({ pathname: '/more/access/[mac]', params: { mac: device.mac } })}
    />
  );
  const parts = devices.filter((device) => device.fixed);
  const here = devices.filter((device) => !device.fixed && device.online);
  const away = devices.filter((device) => !device.fixed && !device.online);
  return (
    <Screen id="access" onRefresh={reload}>
      {error !== null && <Notice text={error} />}
      {actionError !== null && <Notice text={actionError} testID="access.error" />}
      {!data.signInRequired && <Notice tone="warn" title={t.access.openTitle} text={t.access.open} testID="access.open" />}
      {(network?.problems ?? []).map((problem) => <Notice key={problem} tone="warn" text={sentence(problem)} />)}
      {fresh > 0 && (
        <List>
          <Row
            title={t.computers.title} icon="computer" value={`${fresh} ${fresh === 1 ? t.computers.one : t.computers.many}`} valueTone="warn"
            testID="access.computers" onPress={() => router.push('/more/programming/computers')}
          />
        </List>
      )}
      {asking.length > 0 && (
        <Section title={t.access.waiting}>
          {asking.map((one) => {
            const name = short(one.name || one.address || one.key);
            const station = one.kind === 'station';
            return (
              <Panel key={one.key} testID={`access.asking.${one.key}`}>
                <Txt variant="heading">{name}</Txt>
                <Txt variant="small" tone="muted">{[station ? t.access.stationAsks : t.access.asking, one.address].filter(Boolean).join(', ')}</Txt>
                {one.code ? <Txt>{t.access.code(short(one.code))}</Txt> : null}
                <Button
                  small kind="primary" title={t.access.letIn} busy={busy === one.key} testID={`access.asking.${one.key}.yes`}
                  onPress={() => ask({
                    title: t.access.letInAsk(name), text: station ? t.access.stationText : t.access.letInText, points: one.code ? [t.access.code(short(one.code))] : undefined,
                    confirm: t.access.letIn, onConfirm: () => answer(one.key, true),
                  })}
                />
                <Txt variant="small" tone="muted">{station ? t.access.stationNote : t.access.askingNote}</Txt>
              </Panel>
            );
          })}
        </Section>
      )}
      <Section title={t.access.devices} note={network?.simulated ? t.access.simulated : undefined}>
        {network == null
          ? <Notice tone="warn" text={data.devicesError ? sentence(data.devicesError) : t.access.noNetwork} testID="access.noNetwork" />
          : here.length + away.length === 0 ? <Empty text={t.access.noDevices} /> : here.length > 0 && <List>{here.map(row)}</List>}
      </Section>
      {away.length > 0 && <Section title={t.access.away}><List>{away.map(row)}</List></Section>}
      {stations.length > 0 && (
        <Section title={t.access.stations}>
          <List>
            {stations.map((station) => (
              <Row
                key={station.key} title={short(station.name)} icon="computer" testID={`access.station.${station.key}`}
                detail={[
                  station.nameNow ? t.access.stationNow(short(station.nameNow)) : '', station.address, station.here ? '' : t.access.offline,
                  station.byAddress ? t.access.stationAddress : '',
                ].filter(Boolean).join(', ')}
                right={(
                  <Button
                    small kind="danger" title={t.access.takeOff} busy={busy === station.key}
                    onPress={() => ask({
                      title: t.access.takeOffAsk(short(station.name)), text: t.access.takeOffText, confirm: t.access.takeOff, danger: true,
                      onConfirm: () => answer(station.key, false),
                    })}
                  />
                )}
              />
            ))}
          </List>
        </Section>
      )}
      <Section title={t.access.people}>
        <List>
          {(data.people ?? []).map((person) => (
            <Row
              key={person.id} title={short(person.name || person.username)} icon="person" testID={`access.person.${person.username}`}
              detail={person.role === 'admin' ? t.access.everything
                : data.columns.filter((column) => person.permissions.includes(column.id)).map((column) => column.name).join(', ')}
              value={person.disabled ? t.accounts.off : person.ended ? t.ends.ended : person.roleName} valueTone={person.disabled || person.ended ? 'warn' : 'muted'}
              onPress={() => router.push({ pathname: '/more/accounts/[id]', params: { id: person.id } })}
            />
          ))}
        </List>
      </Section>
      {parts.length > 0 && (
        <Section title={t.access.fixed}>
          <List>
            {parts.map((device, index) => (
              // Not all of these have an address of their own.
              <Row key={`${device.mac}.${device.ip}.${index}`} title={short(deviceName(device))} detail={[device.ip, sentence(device.fixed!)].filter(Boolean).join('\n')} />
            ))}
          </List>
        </Section>
      )}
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
