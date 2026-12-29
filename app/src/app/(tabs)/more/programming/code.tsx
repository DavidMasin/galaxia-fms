// The code on the robot: what runs now, and the journal of what ran before, with a note at each.

import { router, Stack } from 'expo-router';
import { useState } from 'react';
import type { CodeEntry, CodeJournal, CodeNow } from '@/api/types-app-robot';
import { Button, Choices, Empty, Field, List, Notice, Panel, Row, Screen, Section, Txt, useAction } from '@/components/ui';
import { moment, short } from '@/lib/access';
import { ifThere, lasted } from '@/lib/programming';
import { codeName, lastStart, loadCode } from '@/lib/robot-tools';
import { ago, count, sentence } from '@/lib/words';
import { useClient } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';
import { r } from '@/strings/app-robot';

export default function Code() {
  const [day, setDay] = useState<'today' | 'before'>('today');
  const [open, setOpen] = useState('');
  const now = useRequest<CodeNow | null>(loadCode, 'robot-code', 3000);
  const journal = useRequest<CodeJournal | null>(
    (client) => ifThere(() => client.get(`/api/v1/robot/code/journal?${day === 'today' ? 'day=today' : 'limit=50'}`)), `code-journal-${day}`, 5000,
  );
  const reload = async () => {
    await Promise.all([now.reload(), journal.reload()]);
  };
  const title = <Stack.Screen options={{ title: r.code.title }} />;
  if (now.data == null) {
    return (
      <Screen id="code">
        {title}
        <Empty text={r.code.older} loading={now.loading && now.data === undefined} error={now.data === null ? null : now.error} onRetry={reload} testID="code.none" />
      </Screen>
    );
  }
  const running = now.error === null && now.data.connected ? now.data.running : null;
  const shown = running ?? now.data.last ?? now.data.running;
  const entries = journal.data?.entries ?? [];
  return (
    <Screen id="code" onRefresh={reload}>
      {title}
      <Panel testID="code.now">
        <Txt variant="small" tone="muted">{running !== null ? r.code.now : r.code.last}</Txt>
        <Txt variant="title">{shown ? short(codeName(shown), 40) || r.code.noName : t.programming.notKnown}</Txt>
        {shown && (
          <>
            {shown.branch ? <Txt variant="small">{short(shown.branch, 80)}</Txt> : null}
            <Txt variant="small" tone="muted">{r.code.since(ago(lastStart(shown)))}</Txt>
          </>
        )}
        {running === null && <Txt variant="small" tone="warn">{r.code.notNow}</Txt>}
      </Panel>
      <Section title={r.code.journal}>
        <Choices
          label={r.code.journal} selected={day} onSelect={setDay} testID="code.day"
          choices={[{ id: 'today', name: r.code.today }, { id: 'before', name: r.code.before }]}
        />
        {journal.data !== undefined && journal.error !== null && <Notice text={journal.error} />}
        {entries.length === 0
          ? <Empty text={r.code.nothing} loading={journal.loading && journal.data === undefined} error={journal.data === undefined ? journal.error : null} onRetry={journal.reload} testID="code.empty" />
          : entries.map((entry) => (
            <Entry key={entry.id} entry={entry} open={open === entry.id} onOpen={() => setOpen(open === entry.id ? '' : entry.id)} reload={journal.reload} />
          ))}
      </Section>
    </Screen>
  );
}

function Entry({ entry, open, onOpen, reload }: { entry: CodeEntry; open: boolean; onOpen: () => void; reload: () => Promise<void> }) {
  const client = useClient();
  const { run, busy, error } = useAction();
  const [note, setNote] = useState<string | null>(null);
  const starts = entry.starts?.length ?? 0;
  const recordings = entry.recordings ?? [];
  return (
    <List testID={`code.entry.${entry.id}`}>
      <Row
        title={short(codeName(entry), 40) || r.code.noName} icon="computer" chevron={false} value={moment(entry.at)} testID={`code.open.${entry.id}`} onPress={onOpen}
        detail={[
          sentence(short(entry.words, 200)), entry.note ? `“${short(entry.note, 200)}”` : '',
          [
            starts > 0 ? r.code.started(starts) : '', recordings.length > 0 ? count(recordings.length, t.programming.recording.toLowerCase()) : '',
            (entry.secondsDriven ?? 0) > 0 ? r.code.driven(lasted(entry.secondsDriven!)) : '',
          ].filter(Boolean).join(', '),
        ].filter(Boolean).join('\n')}
      />
      {open && (
        <Panel style={{ borderWidth: 0 }}>
          {entry.branch || entry.message ? <Txt variant="small">{[short(entry.branch ?? '', 80), short(entry.message ?? '', 120)].filter(Boolean).join(': ')}</Txt> : null}
          {entry.builtOn || entry.builtBy ? <Txt variant="small" tone="muted">{r.code.built(short(entry.builtBy ?? ''), short(entry.builtOn ?? ''))}</Txt> : null}
          {(entry.computers?.length ?? 0) > 0 && <Txt variant="small" tone="muted">{r.code.letIn(entry.computers!.map((name) => short(name)).join(', '))}</Txt>}
          {entry.batteryLow != null && entry.batteryLow > 0 && <Txt variant="small" tone="muted">{sentence(r.code.lowest(entry.batteryLow.toFixed(1)))}</Txt>}
          <Field label={r.code.note} value={note ?? entry.note ?? ''} onChangeText={setNote} multiline maxLength={500} testID="code.note" />
          <Button
            small title={r.code.saveNote} busy={busy !== null} disabled={note === null || note.trim() === (entry.note ?? '')} testID="code.saveNote"
            onPress={async () => {
              if (await run('note', async () => {
                await client.request(`/api/v1/robot/code/journal/${encodeURIComponent(entry.id)}`, { method: 'PATCH', body: { note: note!.trim() } });
                await reload();
              })) {
                setNote(null);
              }
            }}
          />
          {error !== null && <Notice text={error} testID="code.error" />}
        </Panel>
      )}
      {open && recordings.map((one) => (
        <Row
          key={one.id} title={one.title || r.code.recording} detail={[moment(one.started), lasted(one.seconds), one.driver ?? ''].filter(Boolean).join(', ')} icon="film"
          testID={`code.recording.${one.id}`} onPress={() => router.push({ pathname: '/more/programming/recording/[id]', params: { id: one.id } })}
        />
      ))}
    </List>
  );
}
