// The runs of the stopwatch, which are only on this phone.

import { type Href, router } from 'expo-router';
import { useState } from 'react';
import type { PracticeRun } from '@/api/types';
import { clockText } from '@/lib/clock';
import { changeRun, driversOf, lapsOf, removeRun } from '@/lib/practice-phone';
import { resultOf, standingOf } from '@/lib/practice-results';
import { cyclesOf } from '@/lib/practice-runs';
import { dayAndTime } from '@/lib/words';
import { useAsk } from '@/store/dialog';
import { changePhonePractice, phonePractice, usePhonePractice } from '@/store/phone-practice';
import { t as words } from '@/strings';
import { t } from '@/strings/app-practice';
import { DriverProgress } from './practice-progress';
import { QuickNote, ResultPanel, resultText } from './practice-result';
import { Button, Choices, Empty, Field, List, Notice, Row, Screen, Section } from './ui';

const everybody = '*';

export function saveNote(id: number, note: string): boolean {
  changePhonePractice((practice) => changeRun(practice, id, { note }));
  return true;
}

export function PhoneRuns() {
  const { runs } = usePhonePractice();
  const [chosen, setChosen] = useState(everybody);
  const drivers = driversOf(runs);
  const driver = drivers.includes(chosen) ? chosen : drivers.length === 1 ? drivers[0] : everybody;
  const shown = driver === everybody ? runs : runs.filter((run) => run.driver === driver);
  return (
    <Screen id="phoneRuns">
      <Notice tone="muted" text={t.onlyHere} testID="phoneRuns.onlyHere" />
      {runs.length === 0 && <Empty text={t.noRuns} testID="phoneRuns.none" />}
      {drivers.length > 1 && (
        <Choices
          label={t.driver} testID="phoneRuns.driver" selected={driver} onSelect={setChosen}
          choices={[{ id: everybody, name: words.runs.everybody }, ...drivers.map((name) => ({ id: name, name }))]}
        />
      )}
      {driver !== everybody && <DriverProgress key={driver} game={undefined} runs={shown} />}
      {shown.length > 0 && (
        <Section title={words.titles.match.runs}>
          <List>{shown.slice(0, 200).map((run) => <RunRow key={run.id} run={run} />)}</List>
        </Section>
      )}
    </Screen>
  );
}

function RunRow({ run }: { run: PracticeRun }) {
  const result = resultOf(undefined, run);
  return (
    <Row
      testID={`phoneRun.${run.id}`} title={[run.driver || words.drive.nobody, run.partName].join(', ')}
      detail={[dayAndTime(run.startedAt), clockText(Math.round(run.seconds)), run.stopped ? words.runs.stopped : '', run.note ?? ''].filter(Boolean).join(', ')}
      value={result === null ? '' : resultText(result)}
      onPress={() => router.push(`/stopwatch/${run.id}` as Href)}
    />
  );
}

export function PhoneRun({ id }: { id: number }) {
  const { runs } = usePhonePractice();
  const ask = useAsk();
  const run = runs.find((one) => one.id === id);
  const [driver, setDriver] = useState(run?.driver ?? '');
  if (run === undefined) {
    return <Screen id="phoneRun"><Empty text={words.runs.gone} /></Screen>;
  }
  const race = run.part.startsWith('race:');
  const times = race ? lapsOf(run) : cyclesOf(run.marks);
  const fastest = Math.min(...times);
  return (
    <Screen id="phoneRun">
      <ResultPanel
        testID="phoneRun.result" title={run.partName} run={run} standing={standingOf(undefined, runs, run)}
        lines={[
          run.driver || words.drive.nobody, dayAndTime(run.startedAt),
          run.stopped ? `${clockText(Math.round(run.seconds))}, ${words.runs.stopped}` : clockText(Math.round(run.seconds)),
        ]}
      />
      <QuickNote note={run.note ?? ''} onSave={(note) => saveNote(id, note)} testID="phoneRun.note" />
      {times.length > 0 && (
        <Section title={race ? t.lapsTitle : words.runs.cycles}>
          <List testID="phoneRun.times">
            {times.map((time, index) => (
              <Row
                key={index} title={race ? t.lap(index + 1) : words.runs.cycle(index + 1)} value={t.secondsLong(time.toFixed(2))}
                detail={times.length > 1 && time === fastest ? words.runs.fastest : undefined}
              />
            ))}
          </List>
        </Section>
      )}
      <Section title={words.runs.change}>
        <Field label={words.drive.driverName} value={driver} onChangeText={setDriver} maxLength={30} autoCorrect={false} testID="phoneRun.driver" />
        <Button
          title={words.save} disabled={driver.trim() === run.driver} testID="phoneRun.save"
          onPress={() => changePhonePractice((practice) => changeRun(practice, id, { driver: driver.trim() }))}
        />
        <Button
          title={words.runs.delete} kind="danger" testID="phoneRun.delete"
          onPress={() => ask({
            title: words.runs.deleteAsk, text: words.runs.deleteText, confirm: words.runs.delete, danger: true,
            onConfirm: () => {
              changePhonePractice((practice) => removeRun(practice, id));
              if (phonePractice().runs.every((one) => one.id !== id)) {
                router.back();
              }
            },
          })}
        />
      </Section>
    </Screen>
  );
}
