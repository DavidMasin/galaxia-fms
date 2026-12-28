// One button, sensor or light of a field device: what it does, and whether it works.

import { Stack, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { View } from 'react-native';
import type { DeviceChannel, DeviceDetail } from '@/api/types';
import { Button, Choices, Empty, Field, Figure, List, Notice, Panel, Row, Screen, Section, Txt, useAction } from '@/components/ui';
import { readingText } from '@/lib/channel';
import { matchState } from '@/lib/clock';
import {
  type Answers, answered, askedNow, calibration, type DeviceJob, firstAnswers, type JobQuestion, unanswered,
} from '@/lib/jobs';
import { ago, sentence } from '@/lib/words';
import { useAsk } from '@/store/dialog';
import { useClient, useLive, useMay } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';
import { space } from '@/theme';

const groups = ['score', 'match', 'stop', 'show'];

export default function ChannelScreen() {
  const { device: deviceId, channel: channelId } = useLocalSearchParams<{ device: string; channel: string }>();
  const client = useClient();
  const ask = useAsk();
  const mayDevices = useMay('devices');
  const idle = ['pre', 'post'].includes(matchState(useLive('matchTime')));
  const { run, busy, error: actionError } = useAction();
  const [jobs, setJobs] = useState<DeviceJob[] | null>(null);
  const path = `/api/v1/devices/${encodeURIComponent(deviceId)}`;
  const { data, error, loading, reload } = useRequest<{ device: DeviceDetail }>((c) => c.get(path), `channel-${deviceId}`, 1000);
  const channel = data?.device.channels.find((candidate) => candidate.id === channelId);
  if (channel === undefined) {
    return (
      <Screen id="channel">
        <Empty text={t.jobs.gone} loading={loading && data === undefined} error={data ? null : error} onRetry={reload} />
      </Screen>
    );
  }
  const own = `${path}/channels/${encodeURIComponent(channelId)}`;
  const act = (name: string, action: () => Promise<unknown>) => run(name, async () => {
    await action();
    await reload();
  });
  const { job } = channel;
  if (jobs !== null) {
    return (
      <Screen id="channel.job">
        <Stack.Screen options={{ title: channel.name }} />
        <JobForm
          channel={channel} jobs={jobs} busy={busy === 'save'} error={actionError} onCancel={() => setJobs(null)}
          onSave={async (chosen, answers) => {
            if (await act('save', () => client.request(`${own}/job`, { method: 'PUT', body: { job: chosen, answers } }))) {
              setJobs(null);
            }
          }}
        />
      </Screen>
    );
  }
  const reading = readingText(channel);
  return (
    <Screen id="channel" onRefresh={reload}>
      <Stack.Screen options={{ title: channel.name }} />
      <Panel>
        <Txt variant="small" tone="muted">{data!.device.name || deviceId}</Txt>
        {channel.dir === 'in' && <Figure size={34} testID="channel.value">{reading || '–'}</Figure>}
        <Txt testID="channel.does">{job === null ? t.jobs.nothing : sentence(job.text)}</Txt>
        {job?.job === 'custom' && <Txt variant="small" tone="muted">{t.jobs.byHand}</Txt>}
        {channel.check !== null && (
          <Txt variant="small" tone={channel.check.ok ? 'good' : 'bad'}>
            {(channel.check.ok ? t.jobs.triedOk : t.jobs.triedBad)(ago(channel.check.time))}
          </Txt>
        )}
      </Panel>
      {(job?.problems ?? []).map((problem) => <Notice key={problem} tone="warn" text={sentence(problem)} />)}
      {actionError !== null && <Notice text={actionError} testID="channel.error" />}
      {mayDevices && channel.dir === 'out' && (channel.moving ? <Notice tone="muted" text={t.jobs.moves} /> : (
        <Section note={idle ? t.jobs.showNote : t.jobs.notDuring}>
          <Button
            title={t.jobs.show} icon="lamp" busy={busy === 'show'} testID="channel.show"
            disabled={!data!.device.online || !idle} onPress={() => act('show', () => client.post(`${own}/show`))}
          />
        </Section>
      ))}
      {mayDevices && (
        <Section title={t.jobs.didIt}>
          <View style={{ flexDirection: 'row', gap: space.m }}>
            <Button title={t.jobs.worked} icon="check" style={{ flex: 1 }} busy={busy === 'worked'} testID="channel.worked" onPress={() => act('worked', () => client.post(`${own}/checked`, { ok: true }))} />
            <Button title={t.jobs.failed} icon="cross" style={{ flex: 1 }} busy={busy === 'failed'} testID="channel.failed" onPress={() => act('failed', () => client.post(`${own}/checked`, { ok: false }))} />
          </View>
        </Section>
      )}
      {mayDevices && (
        <Section note={idle ? undefined : t.jobs.notDuring}>
          <Button
            title={job === null ? t.jobs.choose : t.jobs.change} kind={job === null ? 'primary' : 'plain'} disabled={!idle}
            busy={busy === 'jobs'} testID="channel.change"
            onPress={() => run('jobs', async () => setJobs((await client.get<{ jobs: DeviceJob[] | null }>(`${own}/jobs`)).jobs ?? []))}
          />
          {job !== null && (
            <Button
              title={t.jobs.clear} kind="danger" disabled={!idle} busy={busy === 'clear'} testID="channel.clear"
              onPress={() => ask({
                title: t.jobs.clearAsk(channel.name), confirm: t.jobs.clear, danger: true,
                onConfirm: () => act('clear', () => client.request(`${own}/job`, { method: 'DELETE' })),
              })}
            />
          )}
        </Section>
      )}
    </Screen>
  );
}

function JobForm({ channel, jobs, busy, error, onSave, onCancel }: {
  channel: DeviceChannel; jobs: DeviceJob[]; busy: boolean; error: string | null;
  onSave: (job: string, answers: Answers) => void; onCancel: () => void;
}) {
  const [chosen, setChosen] = useState<DeviceJob | null>(
    () => jobs.find((job) => job.id === channel.job?.job) ?? (jobs.length === 1 || jobs[0]?.suggested ? jobs[0] : null),
  );
  const [answers, setAnswers] = useState<Answers>(() => (
    chosen === null ? {} : chosen.id === channel.job?.job ? { ...channel.job.answers } : firstAnswers(chosen)
  ));
  const choose = (job: DeviceJob | null) => {
    setChosen(job);
    setAnswers(job === null ? {} : firstAnswers(job));
  };
  if (chosen === null) {
    return (
      <>
        <Txt variant="title">{t.jobs.choose}</Txt>
        {jobs.length === 0 && <Empty text={t.jobs.noJobs} />}
        {groups.map((group) => {
          const own = jobs.filter((job) => job.group === group);
          return own.length > 0 && (
            <Section key={group} title={t.jobs.groups[group]}>
              <List>
                {own.map((job) => (
                  <Row
                    key={job.id} title={job.title} detail={job.about} testID={`job.${job.id}`}
                    value={job.suggested ? t.jobs.made : ''} valueTone="good" onPress={() => choose(job)}
                  />
                ))}
              </List>
            </Section>
          );
        })}
        <Button title={t.cancel} onPress={onCancel} testID="job.cancel" />
      </>
    );
  }
  const missing = unanswered(chosen, answers);
  return (
    <>
      <View style={{ gap: space.s }}>
        <Txt variant="title">{chosen.title}</Txt>
        <Txt tone="muted">{chosen.about}</Txt>
        {jobs.length > 1 && <Button small title={t.jobs.other} onPress={() => choose(null)} style={{ alignSelf: 'flex-start' }} testID="job.other" />}
      </View>
      {chosen.warning !== undefined && chosen.warning !== '' && <Notice tone="warn" text={chosen.warning} />}
      {askedNow(chosen, answers).map((question) => (
        <Question
          key={`${chosen.id}.${question.id}`} question={question} answers={answers} channel={channel}
          onAnswer={(id, value) => setAnswers((before) => answered(before, id, value))}
        />
      ))}
      {error !== null && <Notice text={error} testID="job.error" />}
      <Section note={missing === undefined ? undefined : t.jobs.missing(missing.label)}>
        <Button title={t.jobs.use} kind="primary" busy={busy} disabled={missing !== undefined} onPress={() => onSave(chosen.id, answers)} testID="job.save" />
        <Button title={t.cancel} onPress={onCancel} testID="job.cancel" />
      </Section>
    </>
  );
}

function Question({ question, answers, channel, onAnswer }: {
  question: JobQuestion; answers: Answers; channel: DeviceChannel; onAnswer: (id: string, value: unknown) => void;
}) {
  const answer = answers[question.id];
  const label = `${question.label} ${question.optional ? t.jobs.optional : ''}`.trim();
  const options = question.options ?? [];
  const id = `job.answer.${question.id}`;
  switch (question.kind) {
    case 'choice':
      return (
        <Section title={label} note={question.help}>
          <Choices
            label={label} testID={id} selected={answer === undefined ? undefined : String(answer)} choices={options}
            // A question that need not be answered lets go of its answer with a second press.
            onSelect={(next) => onAnswer(question.id, question.optional && next === answer ? undefined : next)}
          />
        </Section>
      );
    case 'many': {
      const chosen = Array.isArray(answer) ? answer.map(String) : [];
      return (
        <Section title={label} note={question.help}>
          <List>
            {options.map((option) => {
              const on = chosen.includes(option.id);
              return (
                <Row
                  key={option.id} title={option.name} icon={on ? 'check' : 'circle'} iconTone={on ? 'brand' : 'muted'} chevron={false}
                  value={on ? t.yes : t.no} testID={`${id}.${option.id}`}
                  onPress={() => onAnswer(question.id, on ? chosen.filter((one) => one !== option.id) : [...chosen, option.id])}
                />
              );
            })}
          </List>
        </Section>
      );
    }
    case 'yes_no':
      return (
        <Section title={label} note={question.help}>
          <Choices
            label={label} testID={id} selected={answer === true ? 'yes' : 'no'} onSelect={(next) => onAnswer(question.id, next === 'yes')}
            choices={[{ id: 'no', name: t.no }, { id: 'yes', name: t.yes }]}
          />
        </Section>
      );
    case 'number':
      return <NumberAnswer {...{ question, label, answer, channel, onAnswer, id }} />;
    case 'calibrate':
      return <Calibrate {...{ question, answers, channel, onAnswer }} />;
    default:
      return (
        <Field
          label={label} hint={question.help} value={answer === undefined ? '' : String(answer)} testID={id}
          onChangeText={(text) => onAnswer(question.id, text)}
        />
      );
  }
}

function NumberAnswer({ question, label, answer, channel, onAnswer, id }: {
  question: JobQuestion; label: string; answer: unknown; channel: DeviceChannel; id: string;
  onAnswer: (id: string, value: unknown) => void;
}) {
  const [typed, setTyped] = useState(answer === undefined ? '' : String(answer));
  const now = question.id === 'threshold' ? readingText(channel) : '';
  return (
    <Field
      label={label} value={typed} keyboardType="numbers-and-punctuation" testID={id}
      hint={[question.help, now === '' ? '' : t.jobs.now(now)].filter(Boolean).join(' ')}
      onChangeText={(text) => {
        setTyped(text);
        const number = Number(text.replace(',', '.'));
        onAnswer(question.id, text.trim() === '' || Number.isNaN(number) ? undefined : number);
      }}
    />
  );
}

function Calibrate({ question, answers, channel, onAnswer }: {
  question: JobQuestion; answers: Answers; channel: DeviceChannel; onAnswer: (id: string, value: unknown) => void;
}) {
  const [zero, setZero] = useState<number | null>(null);
  const [known, setKnown] = useState<number | null>(null);
  const [worth, setWorth] = useState('');
  const [problem, setProblem] = useState<string | null>(null);
  const take = (keep: (value: number) => void) => {
    if (typeof channel.value === 'number') {
      keep(channel.value);
      setProblem(null);
    } else {
      setProblem(t.jobs.noReading);
    }
  };
  const settle = (from: number | null, to: number | null, text: string) => {
    const value = Number(text.replace(',', '.'));
    if (from === null || to === null || text.trim() === '' || Number.isNaN(value) || value === 0) {
      return;
    }
    const found = calibration(from, to, value);
    setProblem(found === null ? t.jobs.sameReadings : null);
    onAnswer('scale', found?.scale);
    onAnswer('offset', found?.offset);
  };
  const set = answers.scale !== undefined || answers.offset !== undefined;
  return (
    <Section title={question.label} note={question.help ?? t.jobs.calibrate}>
      <Panel>
        <Txt variant="small" tone="muted">{t.jobs.now(readingText(channel) || '–')}</Txt>
        <Button
          small title={`${t.jobs.zero}${zero === null ? '' : `: ${zero}`}`}
          onPress={() => take((value) => {
            setZero(value);
            settle(value, known, worth);
          })}
        />
        <Button
          small title={`${t.jobs.known}${known === null ? '' : `: ${known}`}`}
          onPress={() => take((value) => {
            setKnown(value);
            settle(zero, value, worth);
          })}
        />
        <Field
          label={t.jobs.worth} value={worth} keyboardType="numbers-and-punctuation"
          onChangeText={(text) => {
            setWorth(text);
            settle(zero, known, text);
          }}
        />
        {problem !== null && <Txt variant="small" tone="bad">{problem}</Txt>}
        {set && <Txt variant="small" tone="good">{`× ${String(answers.scale ?? 1)}  + ${String(answers.offset ?? 0)}`}</Txt>}
      </Panel>
    </Section>
  );
}
