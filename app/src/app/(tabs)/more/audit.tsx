import { useState } from 'react';
import { Button, Empty, List, Notice, Row, Screen, useAction } from '@/components/ui';
import { ago } from '@/lib/words';
import { useClient } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';

interface Entry { id: number; at: string; who: string; role: string; device: string; action: string; detail: string; ok: boolean }
const pageSize = 100;

export default function Audit() {
  const client = useClient();
  const { run, busy, error: moreError } = useAction();
  const [older, setOlder] = useState<Entry[]>([]);
  const [ended, setEnded] = useState(false);
  const { data, error, loading, reload } = useRequest<{ entries: Entry[] }>((c) => c.get(`/api/v1/audit?limit=${pageSize}`), 'audit');
  const first = data?.entries ?? [];
  const entries = [...first, ...older.filter((entry) => first.every((other) => other.id !== entry.id))];
  const more = () => run('more', async () => {
    const answer = await client.get<{ entries: Entry[] }>(`/api/v1/audit?limit=${pageSize}&before=${entries.at(-1)!.id}`);
    setOlder([...older, ...answer.entries]);
    setEnded(answer.entries.length < pageSize);
  });
  return (
    <Screen id="audit" onRefresh={reload}>
      {moreError !== null && <Notice text={moreError} />}
      {entries.length === 0
        ? <Empty text={t.audit.none} loading={loading && data === undefined} error={data ? null : error} onRetry={reload} />
        : (
          <List>
            {entries.map((entry) => (
              <Row
                key={entry.id} title={t.audit.actions[entry.action] ?? entry.action} icon={entry.ok ? 'check' : 'cross'} iconTone={entry.ok ? 'good' : 'bad'}
                detail={[entry.detail, entry.who, entry.device, ago(entry.at)].filter(Boolean).join(' · ')}
              />
            ))}
          </List>
        )}
      {entries.length >= pageSize && !ended && <Button title={t.audit.more} busy={busy !== null} onPress={more} />}
    </Screen>
  );
}
