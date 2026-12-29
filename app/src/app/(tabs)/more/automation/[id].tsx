import { Stack, useLocalSearchParams } from 'expo-router';
import type { FieldControl } from '@/api/types';
import { Button, Empty, List, Notice, Panel, Row, Screen, Section, Txt, useAction } from '@/components/ui';
import { automationState, readFieldControl } from '@/lib/automation';
import { ago, sentence } from '@/lib/words';
import { useAsk } from '@/store/dialog';
import { useClient, useMay } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';

interface Entry { seq: number; time: string; automation?: string; text: string }

export default function AutomationScreen() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const client = useClient();
  const ask = useAsk();
  const mayDevices = useMay('devices');
  const mayRunMatches = useMay('run_matches');
  const mayStop = useMay('stop');
  const { run, busy, error: actionError } = useAction();
  const { data, error, loading, reload } = useRequest<FieldControl>(readFieldControl, 'automations', 1000);
  // Also what a person started and what ended at once, which the state alone does not show.
  const log = useRequest<{ entries: Entry[] }>((c) => c.get('/api/v1/automations/log?limit=200'), 'automationLog', 2000);
  const lately = (log.data?.entries ?? []).filter((entry) => entry.automation === id).slice(0, 5);
  const one = data?.automations?.find((candidate) => candidate.id === id);
  if (one === undefined) {
    return (
      <Screen id="automation">
        <Empty text={t.automations.gone} loading={loading && data === undefined} error={data ? null : error} onRetry={reload} />
      </Screen>
    );
  }
  const act = (action: 'run' | 'end' | 'on' | 'off') => run(action, async () => {
    await client.post(`/api/v1/automations/${encodeURIComponent(one.id)}/${action}`);
    await Promise.all([reload(), log.reload()]);
  });
  const state = automationState(one);
  const mayRun = mayDevices || mayRunMatches;
  return (
    <Screen id="automation" onRefresh={reload}>
      <Stack.Screen options={{ title: one.name }} />
      {error !== null && <Notice text={error} />}
      {actionError !== null && <Notice text={actionError} testID="automation.error" />}
      <Panel>
        <Txt variant="heading" tone={state.tone === 'muted' ? 'normal' : state.tone} testID="automation.state">{state.text}</Txt>
        <Txt variant="small" tone="muted">
          {one.lastTime ? t.automations.last(ago(one.lastTime), one.count) : t.automations.never}
        </Txt>
        {one.lastText ? <Txt variant="small" tone="muted">{sentence(one.lastText)}</Txt> : null}
      </Panel>
      <Section title={t.automations.startsWhen}>
        <List>
          <Row title={sentence(one.when)} />
          {(one.conditions ?? []).map((condition) => <Row key={condition} title={sentence(condition)} />)}
        </List>
      </Section>
      <Section title={t.automations.does}>
        <List>{(one.does ?? []).map((step, index) => <Row key={index} title={`${index + 1}. ${sentence(step)}`} />)}</List>
      </Section>
      {one.moves && <Notice tone="warn" text={t.automations.moves} />}
      {one.running && (mayRun || mayStop) && (
        <Button title={t.automations.end} kind="danger" busy={busy === 'end'} onPress={() => act('end')} testID="automation.end" />
      )}
      {!one.running && mayRun && (
        <Button
          title={t.automations.run} icon="play" kind="primary" busy={busy === 'run'} disabled={one.off || one.broken} testID="automation.run"
          onPress={() => ask({
            title: t.automations.runAsk(one.name), text: one.moves ? t.motion.allowText : t.automations.runText,
            confirm: t.automations.run, onConfirm: () => act('run'),
          })}
        />
      )}
      {lately.length > 0 && (
        <Section title={t.automations.lately}>
          <List>{lately.map((entry) => <Row key={entry.seq} title={sentence(entry.text)} detail={ago(entry.time)} />)}</List>
        </Section>
      )}
      {mayDevices && (
        <Button
          title={one.off ? t.automations.turnOn : t.automations.turnOff} busy={busy === 'on' || busy === 'off'}
          onPress={() => act(one.off ? 'on' : 'off')} testID="automation.switch"
        />
      )}
    </Screen>
  );
}
