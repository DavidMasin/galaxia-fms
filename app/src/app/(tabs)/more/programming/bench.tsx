// The field's sensors, lamps and stopwatches while no match runs. Asking for them again and again is also what keeps an
// output on that was switched on here: the field turns it off after the screen is closed.

import { router } from 'expo-router';
import { useState } from 'react';
import { View } from 'react-native';
import type { Bench, BenchOutput, Stopwatch } from '@/api/types';
import type { BenchMeasurements, Measurement } from '@/api/types-app-robot';
import { Button, Choices, Empty, Field, List, Notice, Panel, Row, Screen, Section, Txt, useAction } from '@/components/ui';
import { askedText, loadBench, outputChoices, type OutputValue, seconds, sensorDetail } from '@/lib/bench';
import { codeName } from '@/lib/robot-tools';
import { readingText } from '@/lib/channel';
import { timeOfDay, sentence } from '@/lib/words';
import { useAsk } from '@/store/dialog';
import { useClient, useMay } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';
import { r } from '@/strings/app-robot';

const keyOf = (one: { device: string; channel: string }) => `${one.device}/${one.channel}`;
const pathOf = (one: { device: string; channel: string }) => `/api/v1/bench/outputs/${encodeURIComponent(one.device)}/${encodeURIComponent(one.channel)}`;

export default function BenchScreen() {
  const client = useClient();
  const ask = useAsk();
  const mayDevices = useMay('devices');
  const mayCode = useMay('robot_code');
  const { run, busy, error: actionError } = useAction();
  const [open, setOpen] = useState('');
  const [where, setWhere] = useState('');
  const { data, error, loading, reload } = useRequest(loadBench, 'bench', 500);
  if (data == null) {
    return (
      <Screen id="bench" onRefresh={reload}>
        <Empty text={t.programming.older} loading={loading && data === undefined} error={data === null ? null : error} onRetry={reload} testID="bench.none" />
      </Screen>
    );
  }
  const may = mayDevices || mayCode;
  const { sensors, outputs, stopwatches, robot } = data;
  const { trying, measurements } = data as Bench & BenchMeasurements;
  const act = (what: string, path: string, body: unknown = {}, method = 'POST') => run(what, async () => {
    setWhere(what);
    await client.request(path, { method, body });
    await reload();
  });
  // The field's word is shown where the finger was, as the screen is longer than the phone.
  const refused = (what: string) => actionError !== null && where === what && <Notice text={actionError} testID="bench.error" />;
  const opened = (outputs ?? []).findIndex((output) => keyOf(output) === open);
  const rows = (some: BenchOutput[]) => some.length > 0 && (
    <List>
      {some.map((output) => (
        <Row
          key={keyOf(output)} title={output.name || output.channel} icon="lamp" iconTone={output.byHand ? 'brand' : 'muted'} testID={`bench.output.${keyOf(output)}`}
          detail={[
            output.deviceName || output.device, output.online ? '' : t.devices.offline, output.byHand && output.until ? t.bench.byHand(timeOfDay(output.until)) : '',
            askedText(output.robotAsks), sentence(output.problem),
          ].filter(Boolean).join(', ')}
          value={open === keyOf(output) ? t.close : ''} chevron={open !== keyOf(output) && may}
          onPress={may ? () => setOpen(open === keyOf(output) ? '' : keyOf(output)) : undefined}
        />
      ))}
    </List>
  );
  return (
    <Screen id="bench" onRefresh={reload}>
      {error !== null && <Notice text={error} />}
      {data.inMatch && <Notice tone="warn" text={t.bench.inMatch} testID="bench.inMatch" />}
      {data.stop !== '' && <Notice tone="warn" title={t.bench.stopPressed} text={sentence(data.stop)} />}
      {(sensors ?? []).length + (outputs ?? []).length === 0 && <Empty text={t.bench.none} testID="bench.empty" />}
      {(sensors ?? []).length > 0 && (
        <Section title={t.bench.sensors}>
          {refused('zero')}
          <List>
            {sensors!.map((sensor) => (
              <Row
                key={keyOf(sensor)} title={sensor.name || sensor.channel} detail={sensorDetail(sensor)} testID={`bench.sensor.${keyOf(sensor)}`}
                icon={sensor.type === 'digital' ? (sensor.value === 1 || sensor.value === true ? 'check' : 'circle') : 'chart'}
                iconTone={sensor.online && (sensor.value === 1 || sensor.value === true) ? 'brand' : 'muted'}
                value={sensor.online ? readingText({ type: sensor.type, value: sensor.value, unit: sensor.unit ?? '' }) : t.programming.notKnown}
                valueTone={sensor.online ? 'normal' : 'muted'}
              />
            ))}
          </List>
          {may && <Button small title={t.bench.zero} busy={busy === 'zero'} testID="bench.zero" onPress={() => act('zero', '/api/v1/bench/zero')} />}
        </Section>
      )}
      <Section title={t.bench.stopwatches} note={t.bench.stopwatchNote}>
        {trying ? <Txt variant="small">{r.measure.trying(trying)}</Txt> : null}
        {(stopwatches ?? []).map((one) => (
          <StopwatchPanel
            key={one.id} one={one} measurement={measurements?.find((other) => other.id === one.id)} may={may} busy={busy === one.id} refused={refused(one.id)}
            onClear={() => ask({
              title: t.bench.clearAsk(one.name), confirm: t.bench.clear, danger: true,
              onConfirm: () => act(one.id, `/api/v1/bench/stopwatches/${encodeURIComponent(one.id)}/clear`, {}),
            })}
            onForgetLast={() => act(one.id, `/api/v1/bench/stopwatches/${encodeURIComponent(one.id)}/clear`, { last: true })}
            onDelete={() => ask({
              title: t.bench.deleteAsk(one.name), confirm: t.remove, danger: true,
              onConfirm: () => act(one.id, `/api/v1/bench/stopwatches/${encodeURIComponent(one.id)}`, undefined, 'DELETE'),
            })}
          />
        ))}
        {may && (data.triggers ?? []).length > 0 && (
          <Button title={t.bench.newStopwatch} icon="timer" testID="bench.stopwatch.new" onPress={() => router.push('/more/programming/stopwatch')} />
        )}
      </Section>
      <Measurements data={data} />
      {(outputs ?? []).length > 0 && (
        <Section title={t.bench.outputs} note={t.bench.outputsNote}>
          {/* What is opened stands right below its row, as the list can be longer than the phone. */}
          {rows(outputs!.slice(0, opened + 1))}
          {opened >= 0 && (
            <Output
              key={open} output={outputs![opened]} disabled={busy !== null || data.inMatch} refused={refused('output')}
              onSet={(value) => act('output', pathOf(outputs![opened]), { value })} onRobot={(yes) => act('output', `${pathOf(outputs![opened])}/robot`, { may: yes })}
              onNothingMoves={mayDevices ? (sure) => act('output', `${pathOf(outputs![opened])}/nothing_moves`, { sure }) : null}
            />
          )}
          {rows(outputs!.slice(opened + 1))}
        </Section>
      )}
      <Section title={t.bench.share} note={t.bench.shareNote}>
        {refused('robot')}
        <Choices
          label={t.bench.share} disabled={!may || busy !== null} selected={robot.on ? 'on' : 'off'} testID="bench.robot"
          choices={[{ id: 'off', name: t.devices.off }, { id: 'on', name: t.devices.on }]} onSelect={(id) => act('robot', '/api/v1/bench/robot', { on: id === 'on' })}
        />
        {robot.on && <Txt variant="small" tone="muted">{robot.connected ? t.bench.connected(robot.address) : sentence(robot.problem || t.programming.noLink)}</Txt>}
        {robot.on && (robot.refused ?? []).slice(-3).map((one) => <Notice key={`${one.time} ${one.text}`} tone="warn" text={sentence(one.text)} />)}
      </Section>
    </Screen>
  );
}

// What a Galaxia newer than 1.3.0 measures, in groups by the code and by what was tried. They are set up on the FMS's page.
// With the FMS that has measurements, every stopwatch is one of them too. It stands once, with its comparison in it.
function Measurements({ data }: { data: Bench & BenchMeasurements }) {
  const watches = new Set((data.stopwatches ?? []).map((one) => one.id));
  const others = (data.measurements ?? []).filter((one) => !watches.has(one.id));
  if (others.length === 0) {
    return null;
  }
  return (
    <Section title={r.measure.title} note={r.measure.more}>
      {others.map((one) => (
        <Panel key={one.id} testID={`bench.measurement.${one.id}`}>
          <Txt variant="heading">{one.name}</Txt>
          <Txt variant="title">{one.since ? t.bench.going : measured(one, one.last)}</Txt>
          <Compared one={one} />
          {one.note ? <Txt variant="small" tone="warn">{sentence(one.note)}</Txt> : null}
        </Panel>
      ))}
    </Section>
  );
}

const measured = (one: Measurement, value: number | null | undefined) => (value == null ? '–' : `${Math.round(value * 100) / 100} ${one.unit ?? ''}`.trim());

function Compared({ one }: { one: Measurement }) {
  return (
    <>
      {one.verdict?.words ? (
        <Txt variant="small" tone={one.verdict.state === 'better' ? 'good' : one.verdict.state === 'worse' ? 'warn' : 'muted'} style={{ fontWeight: '600' }}>{sentence(one.verdict.words)}</Txt>
      ) : null}
      {(one.groups ?? []).slice(0, 3).map((group) => (
        <View key={group.key}>
          <Txt variant="small">{[codeName(group.code) || r.measure.noCode, group.trying].filter(Boolean).join(', ')}</Txt>
          <Txt variant="small" tone="muted">
            {r.measure.group(group.count, measured(one, group.average), measured(one, group.best), measured(one, group.spread), group.missed ?? 0)}
          </Txt>
        </View>
      ))}
    </>
  );
}

function StopwatchPanel({ one, measurement, may, busy, refused, onClear, onForgetLast, onDelete }: {
  one: Stopwatch; measurement?: Measurement; may: boolean; busy: boolean; refused: React.ReactNode; onClear: () => void; onForgetLast: () => void; onDelete: () => void;
}) {
  return (
    <Panel testID={`bench.stopwatch.${one.id}`}>
      <Txt variant="heading">{one.name}</Txt>
      <Txt variant="small" tone="muted">{t.bench.fromTo(one.startText, one.stopText)}</Txt>
      <Txt variant="title" testID={`bench.stopwatch.${one.id}.last`}>{one.since !== null ? t.bench.going : seconds(one.last)}</Txt>
      {one.count > 0 && <Txt variant="small">{t.bench.results(one.count, seconds(one.best), seconds(one.average), seconds(one.spread))}</Txt>}
      {measurement !== undefined && one.count > 0 && <Compared one={measurement} />}
      {one.note !== '' && <Txt variant="small" tone="warn">{sentence(one.note)}</Txt>}
      {refused}
      {may && (
        <>
          {one.count > 0 && <Button small title={t.bench.forgetLast} busy={busy} onPress={onForgetLast} />}
          {one.count > 0 && <Button small title={t.bench.clear} disabled={busy} onPress={onClear} testID={`bench.stopwatch.${one.id}.clear`} />}
          <Button small kind="danger" title={t.remove} disabled={busy} onPress={onDelete} testID={`bench.stopwatch.${one.id}.delete`} />
        </>
      )}
    </Panel>
  );
}

// onNothingMoves is null for an account that may not say what is wired to a device.
function Output({ output, disabled, refused, onSet, onRobot, onNothingMoves }: {
  output: BenchOutput; disabled: boolean; refused: React.ReactNode; onSet: (value: OutputValue | null) => void; onRobot: (may: boolean) => void;
  onNothingMoves: ((sure: boolean) => void) | null;
}) {
  const [words, setWords] = useState('');
  const ask = useAsk();
  const choices = outputChoices(output.type);
  if (output.nothingMoves === false) {
    return (
      <Panel testID="bench.output.open">
        <Txt variant="heading">{output.name || output.channel}</Txt>
        {refused}
        <Txt variant="small">{t.bench.maybeMotor}</Txt>
        {onNothingMoves === null ? <Txt variant="small" tone="muted">{t.bench.maybeMotorOther}</Txt> : (
          <List>
            <Row
              title={t.bench.isLamp} icon="circle" chevron={false} testID="bench.isLamp"
              onPress={() => ask({
                title: t.bench.isLampAsk(output.name || output.channel), text: t.bench.isLampText, confirm: t.bench.isLampYes,
                onConfirm: () => onNothingMoves(true),
              })}
            />
          </List>
        )}
      </Panel>
    );
  }
  return (
    <Panel testID="bench.output.open">
      <Txt variant="heading">{output.name || output.channel}</Txt>
      {refused}
      {choices.length > 0
        ? (
          <Choices
            label={output.name} disabled={disabled} selected={undefined} choices={choices} testID="bench.set"
            onSelect={(id) => onSet(choices.find((choice) => choice.id === id)!.value)}
          />
        ) : (
          <>
            <Field label={output.type === 'sound' ? t.bench.soundName : t.bench.words} value={words} onChangeText={setWords} testID="bench.set.words" />
            <Button small title={t.bench.show} disabled={disabled || words.trim() === ''} testID="bench.set.show" onPress={() => onSet(words.trim())} />
          </>
        )}
      {output.byHand && <Button small title={t.bench.giveBack} disabled={disabled} testID="bench.giveBack" onPress={() => onSet(null)} />}
      <Txt variant="small" style={{ fontWeight: '600' }}>{t.bench.mayRobot}</Txt>
      <Choices
        label={t.bench.mayRobot} disabled={disabled} selected={output.robot ? 'yes' : 'no'} testID="bench.mayRobot"
        choices={[{ id: 'no', name: t.no }, { id: 'yes', name: t.yes }]} onSelect={(id) => onRobot(id === 'yes')}
      />
      {output.nothingMoves === true && onNothingMoves !== null && (
        <Button small title={t.bench.notLamp} disabled={disabled} testID="bench.notLamp" onPress={() => onNothingMoves(false)} />
      )}
    </Panel>
  );
}
