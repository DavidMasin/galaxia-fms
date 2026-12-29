// One recording: how it went, what somebody wrote about it, and any value of the robot through it.

import { router, Stack, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import type { Recording, RobotMark, RobotSeries } from '@/api/types';
import type { FieldMark } from '@/api/types-app-robot';
import { RobotValues } from '@/components/robot-values';
import { Button, Choices, Empty, Field, List, Notice, Row, Screen, Section, Txt, useAction } from '@/components/ui';
import { moment, short } from '@/lib/access';
import { lasted, recordingTitle } from '@/lib/programming';
import { sentence } from '@/lib/words';
import { useClient } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';
import { r } from '@/strings/app-robot';

// What the field's own sensors marked can be hundreds, so only the first are listed.
const mostFieldMarks = 20;

export default function RecordingScreen() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const client = useClient();
  const path = `/api/v1/robot/recordings/${encodeURIComponent(id)}`;
  const { run, busy, error: actionError } = useAction();
  const [title, setTitle] = useState<string | null>(null);
  const [note, setNote] = useState<string | null>(null);
  const { data, error, loading, reload } = useRequest<Recording>((c) => c.get(path), `recording-${id}`, 5000);
  if (data === undefined) {
    return <Screen id="recording"><Empty text={t.programming.noRecordings} loading={loading} error={error} onRetry={reload} /></Screen>;
  }
  const change = (what: string, body: Partial<Recording>) => run(what, async () => {
    await client.request(path, { method: 'PATCH', body });
    await reload();
  });
  // A Galaxia newer than 1.3.0 also marks what the field's sensors saw.
  const byPeople = data.marks ?? [];
  const byField = ((data as Recording & { fieldMarks?: FieldMark[] | null }).fieldMarks ?? []).map(({ at, text, source }) => ({ at, text, by: source }));
  const typed = (title !== null && title !== data.title) || (note !== null && note !== data.note);
  return (
    <Screen id="recording" onRefresh={reload}>
      <Stack.Screen options={{ title: recordingTitle(data) }} />
      {(actionError ?? error) !== null && <Notice text={(actionError ?? error)!} testID="recording.error" />}
      <List>
        <Row title={t.programming.started} value={moment(data.started)} />
        <Row title={t.programming.length} value={data.goingOn ? t.programming.goingOn : lasted(data.seconds)} />
        {t.programming.ends[data.end as keyof typeof t.programming.ends] !== undefined && !data.goingOn && (
          <Row
            title={t.programming.ended} value={t.programming.ends[data.end as keyof typeof t.programming.ends]}
            valueTone={['disabled', 'split', 'by_hand'].includes(data.end) ? 'muted' : 'warn'}
          />
        )}
        {data.batteryLow !== null && (
          <Row title={t.programming.battery} value={[data.batteryStart, data.batteryLow].filter((volts) => volts !== null).map((volts) => `${volts!.toFixed(1)} V`).join(' → ')} detail={t.programming.batteryNote} />
        )}
        {data.code?.version ? <Row title={t.programming.code} value={short(data.code.version, 14)} detail={data.code.changed ? t.programming.dirty : data.code.branch} /> : null}
      </List>
      {(data.alerts?.length ?? 0) + (data.limits?.length ?? 0) > 0 && (
        <Section title={t.programming.lookAt}>
          {data.limits?.map((limit) => <Notice key={`${limit.name} ${limit.at}`} tone="warn" title={limit.name} text={t.programming.limitAt(String(limit.worst), limit.at.toFixed(1), lasted(limit.seconds))} />)}
          {data.alerts?.map((alert) => <Notice key={`${alert.text} ${alert.at}`} tone={alert.level === 'error' ? 'bad' : 'warn'} text={sentence(short(alert.text, 200))} />)}
        </Section>
      )}
      {byPeople.length > 0 && <Section title={t.programming.marks}><Marks marks={byPeople} /></Section>}
      {byField.length > 0 && (
        <Section title={r.marks.field} note={byField.length > mostFieldMarks ? r.marks.more(byField.length - mostFieldMarks) : undefined}>
          <Marks marks={byField.slice(0, mostFieldMarks)} />
        </Section>
      )}
      <Section title={t.programming.how}>
        <Choices
          label={t.programming.how} selected={data.result || 'none'} disabled={busy !== null} testID="recording.result"
          choices={[{ id: 'none', name: t.programming.notSaid }, { id: 'good', name: t.programming.good }, { id: 'bad', name: t.programming.bad }]}
          onSelect={(result) => change('result', { result: result === 'none' ? '' : result as 'good' | 'bad' })}
        />
        <Button
          title={data.starred ? t.programming.unstar : t.programming.star} busy={busy === 'star'} testID="recording.star"
          onPress={() => change('star', { starred: !data.starred })}
        />
        <Field label={t.programming.name} value={title ?? data.title} onChangeText={setTitle} maxLength={80} testID="recording.title" />
        <Field label={t.programming.note} value={note ?? data.note} onChangeText={setNote} multiline testID="recording.note" />
        {typed && (
          <Button
            title={t.save} kind="primary" busy={busy === 'words'} testID="recording.save"
            onPress={async () => {
              if (await change('words', { title: (title ?? data.title).trim(), note: (note ?? data.note).trim() })) {
                setTitle(null);
                setNote(null);
              }
            }}
          />
        )}
      </Section>
      {!data.goingOn && (
        <Button title={r.compare.open} icon="swap" testID="recording.compare" onPress={() => router.push({ pathname: '/more/programming/compare', params: { id } })} />
      )}
      <Txt variant="title" accessibilityRole="header">{t.programming.values}</Txt>
      {byPeople.length > 0 && <Txt variant="tiny" tone="muted">{r.compare.markNote}</Txt>}
      <RobotValues
        path={`${path}/values`} id={id} everyMs={data.goingOn ? 3000 : 0} chartQuery={{ points: 400 }}
        loadCharts={async (c, query) => {
          const { series } = await c.get<{ series: RobotSeries[] }>(`${path}/series?${query}`);
          return { series, from: 0, to: Math.max(1, data.seconds), end: data.seconds, marks: byPeople.map((mark) => mark.at) };
        }}
      />
    </Screen>
  );
}

function Marks({ marks }: { marks: RobotMark[] }) {
  return (
    <List>
      {marks.map((mark, index) => <Row key={index} title={short(mark.text, 120) || t.programming.mark} detail={mark.by} value={`${mark.at.toFixed(1)} s`} />)}
    </List>
  );
}
