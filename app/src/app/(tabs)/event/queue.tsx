// The practice queue: a team lines up from its phone, and whoever runs matches makes them from the queue.

import { useEffect, useState } from 'react';
import { View } from 'react-native';
import type { QueueState } from '@/api/types';
import { Button, Choices, Empty, Field, List, Notice, Row, Screen, Section, useAction } from '@/components/ui';
import { ago } from '@/lib/words';
import { useClient, useLive, useMay, useSession } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';
import { space } from '@/theme';

export default function Queue() {
  const client = useClient();
  const { account } = useSession();
  const live = useLive('practiceQueue');
  const mayQueue = useMay('queue');
  const mayJoinOwn = useMay('queue_own');
  const { run, busy, error } = useAction();
  const { data, error: loadError, reload } = useRequest<QueueState>((c) => c.get('/queue/state'), 'queue');
  const [team, setTeam] = useState('');
  const [note, setNote] = useState('');
  const [size, setSize] = useState<string>();
  const [rejoin, setRejoin] = useState<'yes' | 'no'>('no');
  // The live message says when the queue changed; the matches made from it come only with the request.
  useEffect(() => {
    reload();
  }, [live, reload]);

  const entries = data?.Entries ?? [];
  const own = mayQueue ? '' : String(account?.team || '');
  const joining = own !== '' ? own : team;
  const matchSize = data?.MatchSize ?? 6;
  const post = (name: string, path: string, form: Record<string, string> = {}) => (
    run(name, async () => {
      await client.request(path, { method: 'POST', form });
      await reload();
    })
  );
  const inQueue = entries.some((entry) => String(entry.TeamId) === joining);
  return (
    <Screen id="queue" onRefresh={reload}>
      {error !== null && <Notice text={error} testID="queue.error" />}
      {(mayQueue || (mayJoinOwn && own !== '')) && (
        <Section title={own === '' ? t.queue.add : t.queue.joinAs(own)}>
          {own === '' && (
            <Field label={t.queue.teamNumber} value={team} onChangeText={setTeam} keyboardType="number-pad" testID="queue.team" />
          )}
          <Field label={t.queue.note} value={note} onChangeText={setNote} maxLength={100} testID="queue.note" />
          <Button
            title={inQueue ? t.queue.already : t.queue.join} kind="primary" busy={busy === 'join'} testID="queue.join"
            disabled={inQueue || !(Number(joining) > 0)}
            onPress={async () => {
              if (await post('join', '/queue/join', { team: joining, note })) {
                setTeam('');
                setNote('');
              }
            }}
          />
        </Section>
      )}
      <Section title={t.queue.waiting}>
        {entries.length === 0 ? <Empty text={t.queue.empty} error={data ? null : loadError} onRetry={reload} loading={!data && !loadError} /> : (
          <List>
            {entries.map((entry, index) => (
              <Row
                key={entry.Id} testID={`queue.${entry.TeamId}`} title={`${entry.Position}.  ${entry.TeamId}`}
                detail={[entry.Note, ago(entry.JoinedAt)].filter(Boolean).join(', ')}
                right={mayQueue && (
                  <View style={{ flexDirection: 'row', gap: 6 }}>
                    <Button small title="" icon="up" label={t.queue.up(entry.TeamId)} disabled={index === 0} onPress={() => post('up', `/practice/queue/${entry.Id}/up`)} />
                    <Button small title="" icon="down" label={t.queue.down(entry.TeamId)} disabled={index === entries.length - 1} onPress={() => post('down', `/practice/queue/${entry.Id}/down`)} />
                    <Button small title="" icon="close" kind="danger" label={t.queue.remove(entry.TeamId)} onPress={() => post('remove', `/practice/queue/${entry.Id}/remove`)} />
                  </View>
                )}
              />
            ))}
          </List>
        )}
      </Section>
      {mayQueue && entries.length > 0 && (
        <Section title={t.queue.make} note={t.queue.makeNote}>
          <View style={{ gap: space.m }}>
            <Choices
              label={t.queue.size} selected={size ?? String(matchSize)} onSelect={setSize}
              choices={Array.from({ length: matchSize }, (_, index) => String(index + 1)).map((id) => ({ id, name: id }))}
            />
            <Choices
              label={t.queue.rejoin} selected={rejoin} onSelect={setRejoin}
              choices={[{ id: 'no', name: t.queue.leave }, { id: 'yes', name: t.queue.rejoin }]}
            />
            <Button
              title={t.queue.make} busy={busy === 'make'} testID="queue.make"
              onPress={() => post('make', '/practice/queue/make_match', {
                teams: size ?? String(matchSize), rejoin: rejoin === 'yes' ? 'true' : 'false',
              })}
            />
          </View>
        </Section>
      )}
      {(data?.Matches?.length ?? 0) > 0 && (
        <Section title={t.queue.matches}>
          <List>
            {data!.Matches!.map((match) => (
              <Row
                key={match.Id} title={match.ShortName} value={match.OnField ? t.event.onField : ''} valueTone="brand"
                detail={match.Alliances.map((alliance) => alliance.map((number) => number || '–').join(' ')).join('  ·  ')}
              />
            ))}
          </List>
        </Section>
      )}
    </Screen>
  );
}
