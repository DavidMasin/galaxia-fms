import { router, Stack, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import type { Account, Roles } from '@/api/types';
import { HowLong } from '@/components/how-long';
import { Sessions } from '@/components/sessions';
import { Button, Choices, Empty, Field, List, Notice, Row, Screen, Section, Txt, useAction } from '@/components/ui';
import { extraAfter, loadAccess, rightsOf } from '@/lib/access';
import { useAsk } from '@/store/dialog';
import { useClient, useSession } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';

interface Changes { username?: string; name?: string; role?: string; team?: string; password?: string; ends?: string }

export default function AccountEdit() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const isNew = id === 'new';
  const client = useClient();
  const ask = useAsk();
  const { account: me } = useSession();
  const { run, busy, error: actionError } = useAction();
  const [changes, setChanges] = useState<Changes>({});
  const [rights, setRights] = useState<Record<string, boolean>>({});
  const [showRights, setShowRights] = useState(false);
  const [newPassword, setNewPassword] = useState('');
  const accounts = useRequest<{ accounts: Account[] }>((c) => c.get('/api/v1/accounts'), 'accounts');
  const roles = useRequest<Roles>((c) => c.get('/api/v1/roles'), 'roles');
  // Only a Galaxia that answers this can take single permissions away.
  const access = useRequest(loadAccess, 'access');
  const canTake = access.data != null && !isNew;
  const account = accounts.data?.accounts.find((candidate) => String(candidate.id) === id);
  if (roles.data === undefined || (!isNew && account === undefined)) {
    return (
      <Screen id="accountEdit">
        <Empty
          text={t.accounts.gone} loading={roles.loading || accounts.loading} error={roles.error ?? accounts.error}
          onRetry={async () => Promise.all([accounts.reload(), roles.reload()])}
        />
      </Screen>
    );
  }
  const set = (change: Changes) => setChanges({ ...changes, ...change });
  const role = changes.role ?? account?.role ?? 'read-only';
  const team = changes.team ?? (account && account.team > 0 ? String(account.team) : '');
  const path = `/api/v1/accounts/${id}`;
  const patch = (name: string, body: unknown) => run(name, async () => {
    await client.request(path, { method: 'PATCH', body });
    await accounts.reload();
    setChanges({});
    setRights({});
  });
  const values = {
    ...(changes.name !== undefined && { name: changes.name }), ...(changes.role !== undefined && { role: changes.role }),
    ...(changes.team !== undefined && { team: Number(changes.team) || 0 }),
    ...(role !== 'admin' && changes.ends !== undefined && { ends: changes.ends }),
    ...(role !== 'admin' && Object.keys(rights).length > 0 && (canTake ? { permissions: rights } : { extra: extraAfter(account?.extra, rights) })),
  };
  const save = async () => {
    if (!isNew) {
      await patch('save', values);
    } else if (await run('save', () => client.post('/api/v1/accounts', {
      username: (changes.username ?? '').trim(), password: changes.password ?? '', name: changes.name ?? '', role,
      team: Number(team) || 0, extra: role === 'admin' ? [] : extraAfter([], rights),
    }))) {
      router.back();
    }
  };
  const chosen = roles.data.roles.find((candidate) => candidate.id === role);
  const list = rightsOf(roles.data.permissions, chosen, account, rights, canTake);
  const toggle = (id: string, on: boolean) => {
    const before = rightsOf(roles.data!.permissions, chosen, account, {}, canTake).find((right) => right.id === id)!.on;
    const { [id]: _, ...others } = rights;
    setRights(on === before ? others : { ...others, [id]: on });
  };
  return (
    <Screen id="accountEdit">
      <Stack.Screen options={{ title: isNew ? t.accounts.add : (account!.name || account!.username) }} />
      {account?.pending && (
        <Notice tone="warn" title={t.accounts.pendingTitle} text={t.accounts.pendingText}>
          <Button small kind="primary" title={t.accounts.approve} busy={busy === 'approve'} onPress={() => patch('approve', { ...values, pending: false })} testID="accountEdit.approve" />
        </Notice>
      )}
      <Section>
        {isNew && (
          <>
            <Field label={t.login.username} value={changes.username ?? ''} onChangeText={(username) => set({ username })} autoCapitalize="none" autoCorrect={false} testID="accountEdit.username" />
            <Field label={t.login.newPassword} value={changes.password ?? ''} onChangeText={(password) => set({ password })} secureTextEntry textContentType="newPassword" testID="accountEdit.password" />
          </>
        )}
        <Field label={t.account.name} value={changes.name ?? account?.name ?? ''} onChangeText={(name) => set({ name })} testID="accountEdit.name" />
      </Section>
      <Section title={t.accounts.role}>
        <Choices choices={roles.data.roles} selected={role} onSelect={(next) => {
            set({ role: next });
            setRights({});
          }} testID="accountEdit.role" />
        <Txt variant="small" tone="muted">{chosen?.description ?? ''}</Txt>
        {role === 'team' && <Field label={t.request.team} value={team} onChangeText={(next) => set({ team: next.replace(/\D/g, '') })} keyboardType="number-pad" testID="accountEdit.team" />}
      </Section>
      {!isNew && role !== 'admin' && account!.endsAt !== undefined && (
        <HowLong
          endsAt={account!.endsAt} selected={changes.ends} note={account!.ended ? t.ends.over : t.ends.account}
          onSelect={(ends) => set({ ends })} testID="accountEdit.ends"
        />
      )}
      <Section title={t.rights.title} note={role === 'admin' ? t.rights.all : showRights ? (canTake ? t.rights.note : t.rights.noteOlder) : undefined}>
        {role !== 'admin' && !showRights && (
          <List>
            <Row
              title={t.rights.show} detail={list.filter((right) => right.on).map((right) => right.name).join(', ')} icon="key"
              onPress={() => setShowRights(true)} testID="accountEdit.rights"
            />
          </List>
        )}
        {role !== 'admin' && showRights && (
          <List>
            {list.map((right) => (
              <Row
                key={right.id} title={right.name} detail={right.fromRole ? t.rights.fromKind : ''} icon={right.on ? 'check' : 'circle'}
                iconTone={right.on ? (right.fixed ? 'muted' : 'brand') : 'muted'} value={right.on ? t.yes : t.no} chevron={false}
                testID={`accountEdit.right.${right.id}`} onPress={right.fixed ? undefined : () => toggle(right.id, !right.on)}
              />
            ))}
          </List>
        )}
      </Section>
      {actionError !== null && <Notice text={actionError} testID="accountEdit.error" />}
      <Button
        title={isNew ? t.accounts.create : t.save} kind="primary" busy={busy === 'save'} onPress={save} testID="accountEdit.save"
        disabled={isNew ? !changes.username || !changes.password : Object.keys(values).length === 0}
      />
      {!isNew && (
        <Section title={t.account.password} note={t.accounts.passwordNote}>
          <Field label={t.login.newPassword} value={newPassword} onChangeText={setNewPassword} secureTextEntry textContentType="newPassword" />
          <Button
            title={t.accounts.setPassword} busy={busy === 'password'} disabled={newPassword === ''}
            onPress={async () => {
              if (await run('password', () => client.post(`${path}/password`, { password: newPassword }))) {
                setNewPassword('');
              }
            }}
          />
        </Section>
      )}
      {!isNew && !account!.pending && <Sessions path={`${path}/sessions`} title={t.accounts.sessions} note={t.accounts.sessionsNote} />}
      {!isNew && account!.id !== me?.id && (
        <Section>
          <Button
            title={account!.disabled ? t.accounts.turnOn : t.accounts.turnOff} busy={busy === 'disable'} testID="accountEdit.disable"
            onPress={() => patch('disable', { disabled: !account!.disabled })}
          />
          <Button
            title={t.accounts.delete} kind="danger" testID="accountEdit.delete"
            onPress={() => ask({
              title: t.accounts.deleteAsk(account!.name || account!.username), text: t.accounts.loses(
                account!.permissions.includes('*') || account!.role === 'admin' ? t.accounts.everything
                  : list.filter((right) => right.on).map((right) => right.name[0].toLowerCase() + right.name.slice(1)).join(', '),
              ),
              confirm: t.accounts.delete, danger: true, hold: t.hold,
              onConfirm: async () => {
                if (await run('delete', () => client.request(path, { method: 'DELETE' }))) {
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
