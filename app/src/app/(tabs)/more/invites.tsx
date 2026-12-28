import { useState } from 'react';
import { Share } from 'react-native';
import type { Role } from '@/api/types';
import { HowLong } from '@/components/how-long';
import { QrCode } from '@/components/qr-code';
import { Button, Choices, Empty, Field, Figure, List, Notice, Panel, Row, Screen, Section, Txt, useAction } from '@/components/ui';
import { knowsEnds, loadAccess, moment } from '@/lib/access';
import { count } from '@/lib/words';
import { useClient } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';

interface Invite { id: number | string; roleName: string; team: number; name: string; uses: number; maxUses: number; expiresAt: string; endsAt?: string | null }

export default function Invites() {
  const client = useClient();
  const { run, busy, error: actionError } = useAction();
  const [role, setRole] = useState('read-only');
  const [team, setTeam] = useState('');
  const [name, setName] = useState('');
  const [ends, setEnds] = useState('');
  const access = useRequest(loadAccess, 'access');
  const [uses, setUses] = useState('1');
  const [made, setMade] = useState<{ code: string; link: string } | null>(null);
  const roles = useRequest<{ roles: Role[] }>((c) => c.get('/api/v1/roles'), 'roles');
  const { data, error, reload } = useRequest<{ invites: Invite[] }>((c) => c.get('/api/v1/invites'), 'invites');
  const make = () => run('make', async () => {
    setMade(await client.post('/api/v1/invites', {
      role, team: role === 'team' ? Number(team) || 0 : 0, name: name.trim(), extra: [], maxUses: Number(uses), hours: 24,
      ...(ends !== '' && role !== 'admin' && { ends }),
    }));
    await reload();
  });
  if (made !== null) {
    return (
      <Screen id="invite">
        <Panel style={{ alignItems: 'center' }}>
          <QrCode text={made.link} size={240} />
          <Figure size={34} testID="invite.code">{`${made.code.slice(0, 4)} ${made.code.slice(4)}`}</Figure>
          <Txt variant="small" tone="muted" style={{ textAlign: 'center' }}>{t.invites.show}</Txt>
        </Panel>
        <Button title={t.invites.share} onPress={() => Share.share({ message: made.link })} />
        <Button title={t.invites.another} onPress={() => setMade(null)} testID="invite.another" />
      </Screen>
    );
  }
  return (
    <Screen id="invites" onRefresh={reload}>
      {actionError !== null && <Notice text={actionError} />}
      <Section title={t.invites.new} note={t.invites.note}>
        {roles.data === undefined ? <Empty text="" loading={roles.error === null} error={roles.error} onRetry={roles.reload} />
          : <Choices choices={roles.data.roles} selected={role} onSelect={setRole} label={t.accounts.role} testID="invite.role" />}
        <Txt variant="small" tone="muted">{roles.data?.roles.find((one) => one.id === role)?.description ?? ''}</Txt>
        <Field label={t.invites.name} value={name} onChangeText={setName} testID="invite.name" />
        {role === 'team' && <Field label={t.request.team} value={team} onChangeText={(text) => setTeam(text.replace(/\D/g, ''))} keyboardType="number-pad" testID="invite.team" />}
        <Choices
          label={t.invites.uses} selected={uses} onSelect={setUses}
          choices={['1', '5', '20'].map((id) => ({ id, name: t.invites.people(Number(id)) }))}
        />
        {knowsEnds(access.data) && role !== 'admin' && <HowLong selected={ends} note={t.ends.invite} onSelect={setEnds} testID="invite.ends" />}
        <Button title={t.invites.make} kind="primary" busy={busy === 'make'} disabled={role === 'team' && !(Number(team) > 0)} onPress={make} testID="invite.make" />
      </Section>
      <Section title={t.invites.open}>
        {(data?.invites.length ?? 0) === 0 ? <Empty text={t.invites.none} error={data ? null : error} onRetry={reload} /> : (
          <List>
            {data!.invites.map((invite) => (
              <Row
                key={invite.id} title={invite.name || invite.roleName}
                detail={[invite.roleName, invite.team > 0 ? t.account.team(invite.team) : '', count(invite.maxUses - invite.uses, t.invites.useLeft, t.invites.usesLeft), invite.endsAt ? t.ends.until(moment(invite.endsAt)) : ''].filter(Boolean).join(', ')}
                right={(
                  <Button
                    small kind="danger" title={t.remove} onPress={() => run('remove', async () => {
                      await client.request(`/api/v1/invites/${invite.id}`, { method: 'DELETE' });
                      await reload();
                    })}
                  />
                )}
              />
            ))}
          </List>
        )}
      </Section>
    </Screen>
  );
}
