// One practice run: how it went, its cycles, and what was wrong with the name put right.

import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import type { PracticeRun } from '@/api/types';
import { Button, Empty, Field, List, Notice, Row, Screen, Section, useAction } from '@/components/ui';
import { clockText } from '@/lib/clock';
import { cyclesOf, pointsOf } from '@/lib/practice-runs';
import { dayAndTime } from '@/lib/words';
import { useAsk } from '@/store/dialog';
import { useClient, useLive, useMay } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';

export default function Run() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const client = useClient();
  const ask = useAsk();
  const game = useLive('game');
  const mayRun = useMay('run_matches');
  const { run: act, busy, error: failed } = useAction();
  const [driver, setDriver] = useState<string | null>(null);
  const [note, setNote] = useState<string | null>(null);
  const { data, error, loading, reload } = useRequest<PracticeRun | null>(async (c) => {
    const answer = await c.get<{ runs: PracticeRun[] | null }>('/api/v1/practice/runs?limit=200');
    return (answer.runs ?? []).find((one) => String(one.id) === id) ?? null;
  }, `run-${id}`);
  if (data == null) {
    return <Screen id="run"><Empty text={t.runs.gone} loading={loading && data === undefined} error={error} onRetry={reload} /></Screen>;
  }
  const cycles = cyclesOf(data.marks);
  const robots = Object.entries(data.teams).filter(([, team]) => team > 0);
  const path = `/api/v1/practice/runs/${data.id}`;
  const changed = (driver !== null && driver.trim() !== data.driver) || (note !== null && note.trim() !== (data.note ?? ''));
  const save = () => act('save', async () => {
    await client.request(path, { method: 'PATCH', body: { driver: (driver ?? data.driver).trim(), note: (note ?? data.note ?? '').trim() } });
    await reload();
  });
  return (
    <Screen id="run" onRefresh={reload}>
      <Section title={data.partName}>
        <List testID="run.numbers">
          <Row title={t.runs.started} value={dayAndTime(data.startedAt)} />
          <Row
            title={t.runs.length} value={clockText(Math.round(data.seconds))}
            detail={data.stopped ? t.runs.stoppedOf(clockText(Math.round(data.plannedSeconds))) : undefined}
          />
          <Row title={t.runs.points} value={String(pointsOf(game, data))} />
          <Row title={t.logs.lowestBattery} icon="battery" value={data.minBattery > 0 ? `${data.minBattery.toFixed(1)} V` : '–'} />
          <Row title={t.logs.away} icon="noWifi" value={`${data.linkLostSec.toFixed(1)} s`} />
        </List>
      </Section>
      {robots.length > 0 && (
        <Section title={t.drive.robots}>
          <List>
            {robots.map(([station, team]) => (
              <Row
                key={station} title={String(team)} detail={t.runs.robotDetail} icon="chart" testID={`run.log.${station}`}
                onPress={() => router.push({ pathname: '/match/robot-log', params: { start: data.startedAt, station, team: String(team) } })}
              />
            ))}
          </List>
        </Section>
      )}
      {cycles.length > 0 && (
        <Section title={t.runs.cycles}>
          <List testID="run.cycles">
            {cycles.map((cycle, index) => (
              <Row
                key={index} title={t.runs.cycle(index + 1)} value={`${cycle.toFixed(1)} s`}
                valueTone={cycles.length > 1 && cycle === Math.min(...cycles) ? 'good' : 'normal'}
                detail={cycles.length > 1 && cycle === Math.min(...cycles) ? t.runs.fastest : undefined}
              />
            ))}
          </List>
        </Section>
      )}
      {mayRun && (
        <Section title={t.runs.change}>
          <Field label={t.drive.driverName} value={driver ?? data.driver} onChangeText={setDriver} maxLength={30} testID="run.driver" />
          <Field label={t.runs.note} value={note ?? data.note ?? ''} onChangeText={setNote} maxLength={200} testID="run.note" />
          <Button title={t.save} kind="primary" disabled={!changed} busy={busy === 'save'} onPress={save} testID="run.save" />
          <Button
            title={t.runs.delete} kind="danger" busy={busy === 'delete'} testID="run.delete"
            onPress={() => ask({
              title: t.runs.deleteAsk, text: t.runs.deleteText, confirm: t.runs.delete, danger: true,
              onConfirm: async () => {
                if (await act('delete', () => client.request(path, { method: 'DELETE' }))) {
                  router.back();
                }
              },
            })}
          />
          {failed !== null && <Notice text={failed} testID="run.error" />}
        </Section>
      )}
      {!mayRun && data.note ? <Notice tone="muted" text={data.note} /> : null}
    </Screen>
  );
}
