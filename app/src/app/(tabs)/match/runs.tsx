// The practice runs, and how each driver is doing.

import { router } from 'expo-router';
import { useState } from 'react';
import type { PracticeRun } from '@/api/types';
import { DriverProgress } from '@/components/practice-progress';
import { resultText } from '@/components/practice-result';
import { StopwatchRow } from '@/components/practice-rows';
import { Choices, Empty, List, Row, Screen, Section } from '@/components/ui';
import { clockText } from '@/lib/clock';
import { resultOf } from '@/lib/practice-results';
import { byDriver } from '@/lib/practice-runs';
import { count, dayAndTime } from '@/lib/words';
import { useLive } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';

const everybody = '*';

export default function Runs() {
  const game = useLive('game');
  const newest = useLive('practice')?.lastRun?.id;
  const { data, error, loading, reload } = useRequest<{ runs: PracticeRun[] | null }>(
    (client) => client.get('/api/v1/practice/runs?limit=500'), 'runs-all', 15000,
  );
  const [chosen, setChosen] = useState(everybody);
  const runs = data?.runs ?? [];
  const drivers = byDriver(game, runs);
  const driver = drivers.find((one) => one.driver === chosen);
  const shown = driver === undefined ? runs : runs.filter((run) => run.driver === driver.driver);
  if (runs.length === 0) {
    return (
      <Screen id="runs" onRefresh={reload}>
        <Empty text={t.runs.none} loading={loading && !data} error={data ? null : error} onRetry={reload} testID="runs.none" />
        <List><StopwatchRow runs /></List>
      </Screen>
    );
  }
  return (
    <Screen id="runs" onRefresh={reload}>
      {drivers.length > 1 && (
        <Choices
          label={t.drive.driver} testID="runs.driver" selected={driver === undefined ? everybody : chosen} onSelect={setChosen}
          choices={[{ id: everybody, name: t.runs.everybody }, ...drivers.map((one) => ({ id: one.driver, name: one.driver || t.drive.nobody }))]}
        />
      )}
      {driver === undefined && drivers.length > 1 ? (
        <Section title={t.runs.drivers}>
          <List testID="runs.summary">
            {drivers.map((one) => (
              <Row
                key={one.driver} title={one.driver || t.drive.nobody} icon="person" onPress={() => setChosen(one.driver)}
                detail={[count(one.runs, t.runs.run, t.runs.runs), clockText(Math.round(one.seconds))].join(', ')}
                value={one.averageCycle === null ? '' : t.drive.averageCycle(one.averageCycle.toFixed(1))}
              />
            ))}
          </List>
        </Section>
      ) : (
        <>
          <Section title={(driver ?? drivers[0]).driver || t.drive.nobody}>
            <Summary of={driver ?? drivers[0]} />
          </Section>
          <DriverProgress key={(driver ?? drivers[0]).driver} game={game} runs={shown} />
        </>
      )}
      <Section title={t.titles.match.runs}>
        <List>
          {shown.map((run) => ({ run, result: resultOf(game, run) })).map(({ run, result }) => (
            <Row
              key={run.id} testID={`run.${run.id}`} title={[run.driver || t.drive.nobody, run.partName].join(', ')}
              detail={[
                dayAndTime(run.startedAt), clockText(Math.round(run.seconds)), run.stopped ? t.runs.stopped : '', run.note ?? '',
              ].filter(Boolean).join(', ')}
              value={[
                run.id === newest ? t.runs.last : '', result === null ? '' : resultText(result),
              ].filter(Boolean).join(', ')}
              onPress={() => router.push({ pathname: '/match/run/[id]', params: { id: run.id } })}
            />
          ))}
        </List>
      </Section>
      <List><StopwatchRow runs /></List>
    </Screen>
  );
}

function Summary({ of }: { of: ReturnType<typeof byDriver>[number] }) {
  const seconds = (value: number | null) => (value === null ? '–' : `${value.toFixed(1)} s`);
  return (
    <List testID="runs.summary">
      <Row title={t.runs.amount} value={String(of.runs)} />
      <Row title={t.runs.time} value={clockText(Math.round(of.seconds))} />
      <Row title={t.runs.bestPoints} value={String(of.bestPoints)} />
      <Row title={t.runs.bestCycle} value={seconds(of.bestCycle)} />
      <Row title={t.runs.averageCycle} value={seconds(of.averageCycle)} />
    </List>
  );
}
