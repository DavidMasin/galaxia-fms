// What the field's computer does: run matches (FMS mode) or normal practice, and changing between them.

import type { FieldAppState } from '@/api/types';
import { Button, Empty, HoldButton, List, Notice, Panel, Pill, Row, Screen, Section, Txt, useAction } from '@/components/ui';
import { matchState } from '@/lib/clock';
import { sentence } from '@/lib/words';
import { useClient, useLive, useMay } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';

const stepIcons = { done: 'check', failed: 'cross', running: 'timer', waiting: 'warning' } as const;
const stepTones = { done: 'good', failed: 'bad', running: 'brand', waiting: 'warn' } as const;

export default function FieldMode() {
  const client = useClient();
  const time = useLive('matchTime');
  const mayChange = useMay('field_mode');
  const { run, busy, error: actionError } = useAction();
  const { data, error, loading, reload } = useRequest<FieldAppState>((c) => c.get('/api/v1/field-app/state'), 'field-app', 1500);
  if (data === undefined) {
    return <Screen id="mode"><Empty text="" loading={loading} error={error} onRetry={reload} /></Screen>;
  }
  const act = (name: string, body: unknown = {}) => run(name, async () => {
    await client.post(`/api/v1/field-app/${name}`, body);
    await reload();
  });
  const idle = ['pre', 'post'].includes(matchState(time));
  const change = data.change;
  const running = change?.state === 'running';
  const waiting = change?.steps.some((step) => step.state === 'waiting');
  return (
    <Screen id="mode" onRefresh={reload}>
      {error !== null && <Notice text={running ? t.mode.gone : error} tone="warn" />}
      {data.simulated && <Notice tone="muted" text={t.mode.simulated} />}
      {actionError !== null && <Notice text={actionError} />}
      {change !== null && (
        <Section title={running ? t.mode.changing : t.mode.lastChange}>
          <List>
            {change.steps.map((step) => (
              <Row
                key={step.id} title={step.title} icon={stepIcons[step.state as keyof typeof stepIcons] ?? 'more'}
                iconTone={stepTones[step.state as keyof typeof stepTones] ?? 'muted'}
                detail={[step.error ?? step.detail, ...(step.state === 'waiting' ? (step.manual ?? []) : [])].filter(Boolean).join('\n')}
              />
            ))}
          </List>
          {mayChange && waiting && <Button title={t.mode.didIt} kind="primary" busy={busy === 'confirm'} onPress={() => act('confirm')} testID="mode.confirm" />}
          {mayChange && running && <Button title={t.mode.cancel} busy={busy === 'cancel'} onPress={() => act('cancel')} testID="mode.cancel" />}
          {mayChange && !running && (
            <>
              {change.state === 'failed' && <Button title={t.mode.undo} busy={busy === 'undo'} onPress={() => act('undo')} testID="mode.undo" />}
              <Button title={t.close} busy={busy === 'dismiss'} onPress={() => act('dismiss')} />
            </>
          )}
        </Section>
      )}
      {!running && data.modes.map((mode) => {
        const current = mode.id === data.mode;
        return (
          <Panel key={mode.id} testID={`mode.${mode.id}`}>
            <Txt variant="heading">{mode.title}</Txt>
            <Txt variant="small" tone="muted">{mode.description}</Txt>
            {current && <Pill text={t.mode.now} tone="good" />}
            {mode.blocker ? <Txt variant="small" tone="warn">{sentence(mode.blocker)}</Txt> : null}
            {!current && mayChange && (
              <HoldButton
                title={t.mode.switchTo(mode.title)} holdTitle={t.mode.hold} testID={`mode.${mode.id}.switch`}
                disabled={!idle || Boolean(mode.blocker)} busy={busy === 'mode'} onDone={() => act('mode', { mode: mode.id })}
              />
            )}
          </Panel>
        );
      })}
      {!idle && mayChange && <Notice tone="muted" text={t.mode.notDuring} />}
      <Section title={t.mode.network}>
        <List>
          <Row title={t.mode.radio} icon="radio" iconTone={data.radio.reachable ? 'good' : 'bad'} detail={data.radio.detail} />
          <Row title={t.mode.switch} icon="swap" detail={[data.switch.model, data.switch.detail].filter(Boolean).join(', ')} />
        </List>
      </Section>
    </Screen>
  );
}
