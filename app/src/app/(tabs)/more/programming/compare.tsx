// Two recordings laid over each other: what the field knows of both, and any value of the robot through both.

import { Stack, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import type { Recording, RobotSeries } from '@/api/types';
import { RobotValues } from '@/components/robot-values';
import { Choices, Button, Empty, List, Panel, Row, Screen, Section, Txt } from '@/components/ui';
import { moment } from '@/lib/access';
import { type Align, differences, hasMode, moved, shiftOf } from '@/lib/compare';
import { lasted, recordingTitle } from '@/lib/programming';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';
import { r } from '@/strings/app-robot';

const pathOf = (id: string) => `/api/v1/robot/recordings/${encodeURIComponent(id)}`;

export default function Compare() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const [other, setOther] = useState('');
  const [align, setAlign] = useState<Align>('start');
  const pair = useRequest<{ first: Recording; second: Recording | null }>(async (client) => {
    const [first, second] = await Promise.all([client.get<Recording>(pathOf(id)), other === '' ? null : client.get<Recording>(pathOf(other))]);
    return { first, second };
  }, `compare-${id}-${other}`);
  const list = useRequest<{ recordings: Recording[] | null } | null>(async (client) => (other === '' ? client.get('/api/v1/robot/recordings?limit=100') : null), `compare-list-${other === ''}`);
  const title = <Stack.Screen options={{ title: r.compare.title }} />;
  if (pair.data === undefined) {
    return <Screen id="compare">{title}<Empty text={t.programming.noRecordings} loading={pair.error === null} error={pair.error} onRetry={pair.reload} /></Screen>;
  }
  const { first, second } = pair.data;
  const line = (recording: Recording) => `${recordingTitle(recording)}, ${moment(recording.started)}`;
  if (second === null) {
    const others = (list.data?.recordings ?? []).filter((one) => one.id !== id && !one.goingOn);
    return (
      <Screen id="compare">
        {title}
        <Section title={r.compare.pick}>
          <Txt variant="small" tone="muted">{`${r.compare.first}: ${line(first)}`}</Txt>
          {others.length === 0
            ? <Empty text={r.compare.noOther} loading={list.data === undefined && list.error === null} error={list.error} onRetry={list.reload} testID="compare.none" />
            : (
              <List>
                {others.map((one) => (
                  <Row
                    key={one.id} title={`${one.starred ? '★ ' : ''}${recordingTitle(one)}`} icon="film" testID={`compare.with.${one.id}`} chevron={false}
                    detail={[moment(one.started), lasted(one.seconds), one.note].filter(Boolean).join(', ')} onPress={() => setOther(one.id)}
                  />
                ))}
              </List>
            )}
        </Section>
      </Screen>
    );
  }
  const by = shiftOf(first, second, align);
  const rows = differences(first, second);
  return (
    <Screen id="compare">
      {title}
      <Panel testID="compare.both">
        <Txt variant="small" tone="brand" style={{ fontWeight: '600' }}>{`— ${r.compare.first}: ${line(first)}`}</Txt>
        <Txt variant="small" tone="warn" style={{ fontWeight: '600' }}>{`- - ${r.compare.second}: ${line(second)}`}</Txt>
        <Button small title={r.compare.other} testID="compare.other" onPress={() => setOther('')} />
      </Panel>
      <Section title={r.compare.differences} note={first.code?.changed || second.code?.changed ? r.compare.dirty : undefined}>
        <List testID="compare.differences">
          {rows.map((row) => <Row key={row.name} title={row.name} value={`${row.first} → ${row.second}`} valueTone="normal" />)}
        </List>
      </Section>
      <Section title={r.compare.from} note={hasMode(first, align) && hasMode(second, align) ? undefined : r.compare.withoutMode}>
        <Choices
          label={r.compare.from} selected={align} onSelect={setAlign} testID="compare.align"
          choices={(['start', 'auto', 'teleop'] as const).map((one) => ({ id: one, name: r.compare[one] }))}
        />
      </Section>
      <RobotValues
        path={`${pathOf(id)}/values`} id={`${id}-${other}-${align}`} everyMs={0} chartQuery={{ points: 400 }}
        loadCharts={async (client, query) => {
          const ask = async (which: string) => (await client.get<{ series: RobotSeries[] | null }>(`${pathOf(which)}/series?${query}`)).series ?? [];
          const [mine, theirs] = await Promise.all([ask(id), ask(other)]);
          return {
            series: mine, end: first.seconds, from: Math.min(0, by), to: Math.max(1, first.seconds, second.seconds + by),
            second: { series: moved(theirs, by), end: second.seconds + by },
          };
        }}
      />
    </Screen>
  );
}
