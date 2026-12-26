import { router, Stack, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import type { Account, Role } from '@/api/types';
import { Sessions } from '@/components/sessions';
import { Button, Choices, Empty, Field, Notice, Screen, Section, Txt, useAction } from '@/components/ui';
import { useAsk } from '@/store/dialog';
import { useClient, useSession } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';

interface Changes { username?: string; name?: string; role?: string; team?: string; password?: string }

export default function AccountEdit() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const isNew = id === 'new';
  const client = useClient();
  const ask = useAsk();
  const { account: me } = useSession();
  const { run, busy, error: actionError } = useAction();
  const [changes, setChanges] = useState<Changes>({});
  const [newPassword, setNewPassword] = useState('');
  const accounts = useRequest<{ accounts: Account[] }>((c) => c.get('/api/v1/accounts'), 'accounts');
  const roles = useRequest<{ roles: Role[] }>((c) => c.get('/api/v1/roles'), 'roles');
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
  });
  const values = {
    ...(changes.name !== undefined && { name: changes.name }), ...(changes.role !== undefined && { role: changes.role }),
    ...(changes.team !== undefined && { team: Number(changes.team) || 0 }),
  };
  const save = async () => {
    if (!isNew) {
      await patch('save', values);
    } else if (await run('save', () => client.post('/api/v1/accounts', {
      username: (changes.username ?? '').trim(), password: changes.password ?? '', name: changes.name ?? '', role,
      team: Number(team) || 0, extra: [],
    }))) {
      router.back();
    }
  };
  const chosen = roles.data.roles.find((candidate) => candidate.id === role);
  return (
    <Screen id="accountEdit">
      <Stack.Screen options={{ title: isNew ? t.accounts.add : (account!.name || account!.username) }} />
      {actionError !== null && <Notice text={actionError} testID="accountEdit.error" />}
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
        <Choices choices={roles.data.roles} selected={role} onSelect={(next) => set({ role: next })} testID="accountEdit.role" />
        <Txt variant="small" tone="muted">{chosen?.description ?? ''}</Txt>
        {role === 'team' && <Field label={t.request.team} value={team} onChangeText={(next) => set({ team: next.replace(/\D/g, '') })} keyboardType="number-pad" testID="accountEdit.team" />}
      </Section>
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
              title: t.accounts.deleteAsk(account!.name || account!.username), confirm: t.accounts.delete, danger: true, hold: t.hold,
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
