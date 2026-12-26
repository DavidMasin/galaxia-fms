import { useState } from 'react';
import { Button, Field, List, Notice, Panel, Row, Screen, Section, Txt, useAction } from '@/components/ui';
import { ago } from '@/lib/words';
import { useAsk } from '@/store/dialog';
import { useClient, useSession } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';

interface DeviceSession { id: string | number; device: string; app: string; address: string; lastSeenAt: string; current: boolean }

export default function AccountScreen() {
  const client = useClient();
  const ask = useAsk();
  const { account, field, signOut, refreshAccount } = useSession();
  const { run, busy, error } = useAction();
  const [name, setName] = useState<string | null>(null);
  const [current, setCurrent] = useState('');
  const [password, setPassword] = useState('');
  const [changed, setChanged] = useState(false);
  const sessions = useRequest<{ sessions: DeviceSession[] }>((c) => c.get('/api/v1/auth/sessions'), 'sessions');
  if (account === null) {
    return <Screen id="account">{null}</Screen>;
  }
  return (
    <Screen id="account" onRefresh={sessions.reload}>
      <Panel>
        <Txt variant="title">{account.name || account.username}</Txt>
        <Txt tone="muted">{[account.username, account.roleName, account.team > 0 ? t.account.team(account.team) : ''].filter(Boolean).join(', ')}</Txt>
        <Txt variant="small" tone="muted">{t.account.onField(field?.name ?? '')}</Txt>
      </Panel>
      {error !== null && <Notice text={error} testID="account.error" />}
      <Section title={t.account.name}>
        <Field label={t.account.name} value={name ?? account.name} onChangeText={setName} testID="account.name" />
        {name !== null && name !== account.name && (
          <Button
            title={t.save} kind="primary" busy={busy === 'name'} testID="account.saveName"
            onPress={() => run('name', async () => {
              await client.post('/api/v1/auth/profile', { name });
              await refreshAccount();
              setName(null);
            })}
          />
        )}
      </Section>
      <Section title={t.account.password} note={t.account.passwordNote}>
        <Field label={t.account.currentPassword} value={current} onChangeText={setCurrent} secureTextEntry textContentType="password" testID="account.current" />
        <Field label={t.login.newPassword} value={password} onChangeText={setPassword} secureTextEntry textContentType="newPassword" testID="account.password" />
        <Button
          title={t.account.changePassword} busy={busy === 'password'} disabled={current === '' || password === ''} testID="account.savePassword"
          onPress={async () => {
            const done = await run('password', () => client.post('/api/v1/auth/password', { current, password }));
            setChanged(done);
            if (done) {
              setCurrent('');
              setPassword('');
              sessions.reload();
            }
          }}
        />
        {changed && <Notice tone="good" text={t.account.passwordChanged} />}
      </Section>
      <Section title={t.account.sessions} note={t.account.sessionsNote}>
        <List>
          {(sessions.data?.sessions ?? []).map((session) => (
            <Row
              key={session.id} title={session.device || session.app || session.address}
              detail={[session.app, ago(session.lastSeenAt)].filter(Boolean).join(', ')} value={session.current ? t.account.thisPhone : ''}
              right={!session.current && (
                <Button
                  small title={t.account.signOutThat} label={t.account.signOutLabel(session.device)}
                  onPress={() => run('session', async () => {
                    await client.request(`/api/v1/auth/sessions/${session.id}`, { method: 'DELETE' });
                    await sessions.reload();
                  })}
                />
              )}
            />
          ))}
        </List>
      </Section>
      <Button
        title={t.account.signOut} kind="danger" testID="account.signOut"
        onPress={() => ask({ title: t.account.signOutAsk(field?.name ?? ''), confirm: t.account.signOut, danger: true, onConfirm: signOut })}
      />
    </Screen>
  );
}
