import { Button, List, Row, Section, useAction, Notice } from '@/components/ui';
import { ago } from '@/lib/words';
import { useClient } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';

interface DeviceSession { id: number; device: string; address: string; lastSeenAt: string | null; current: boolean }

// Where an account is signed in, and a way to sign it out there. path is the account's sessions in the API.
export function Sessions({ path, title, note }: { path: string; title: string; note: string }) {
  const client = useClient();
  const { run, busy, error } = useAction();
  const { data, error: loadError, reload } = useRequest<{ sessions: DeviceSession[] }>((c) => c.get(path), path);
  const sessions = data?.sessions ?? [];
  return (
    <Section title={title} note={data !== undefined && sessions.length === 0 ? t.account.nowhere : note}>
      {(error ?? loadError) !== null && <Notice text={(error ?? loadError)!} />}
      {sessions.length > 0 && (
        <List>
          {sessions.map((session) => (
            <Row
              key={session.id} title={session.device || session.address} testID={`session.${session.id}`}
              detail={[session.address, ago(session.lastSeenAt)].filter(Boolean).join(', ')} value={session.current ? t.account.thisPhone : ''}
              right={!session.current && (
                <Button
                  small title={t.account.signOutThat} label={t.account.signOutLabel(session.device)} busy={busy === String(session.id)}
                  onPress={() => run(String(session.id), async () => {
                    await client.request(`${path}/${session.id}`, { method: 'DELETE' });
                    await reload();
                  })}
                />
              )}
            />
          ))}
        </List>
      )}
    </Section>
  );
}
