// What the field does by itself: its automations and checks, which button scores what, and which light shows what.

import { router } from 'expo-router';
import { View } from 'react-native';
import { Motion } from '@/components/motion';
import { Button, Empty, List, Notice, Row, Screen, Section, useAction } from '@/components/ui';
import { sentence } from '@/lib/words';
import { automationState, readFieldControl } from '@/lib/automation';
import { useAsk } from '@/store/dialog';
import { useClient, useLive, useMay } from '@/store/session';
import { useRequest } from '@/store/use-request';
import type { FieldControl, GameView } from '@/api/types';
import { t } from '@/strings';
import { space } from '@/theme';

interface Action { score?: string; op?: string; value?: unknown; alliance?: string; robot?: number; field?: string; station?: string }
interface Bindings {
  set: {
    inputs: { id: string; device: string; channel: string; action: Action }[] | null;
    outputs: { id: string; device: string; channel: string; when?: string; on?: string; value?: string }[] | null;
  };
  problems: unknown[] | null;
  error?: string;
}

function actionText(game: GameView | undefined, action: Action): string {
  if (action.score) {
    const element = game?.elements.find((candidate) => candidate.id === action.score);
    const alliance = game?.alliances.find((candidate) => candidate.id === action.alliance);
    return [alliance?.name, element?.name ?? action.score, action.op?.replaceAll('_', ' '), action.value === undefined ? '' : String(action.value)]
      .filter(Boolean).join(' ');
  }
  return [action.field?.replaceAll('_', ' '), action.station].filter(Boolean).join(' ');
}

export default function Automations() {
  const client = useClient();
  const ask = useAsk();
  const mayDevices = useMay('devices');
  const mayRunMatches = useMay('run_matches');
  const mayStop = useMay('stop') || mayDevices || mayRunMatches;
  const mayRun = mayDevices || mayRunMatches;
  const { run, busy, error: actionError } = useAction();
  const { data, error, loading, reload } = useRequest<FieldControl>(readFieldControl, 'automations', 2000);
  const act = (name: string, path: string, body?: unknown) => run(name, async () => {
    await client.post(path, body);
    await reload();
  });
  const automations = data?.automations ?? [];
  const failing = (data?.checks ?? []).filter((check) => !check.ok);
  return (
    <Screen id="automations" onRefresh={reload}>
      {data !== undefined && error !== null && <Notice text={error} />}
      {actionError !== null && <Notice text={actionError} testID="automations.error" />}
      {[data?.broken, data?.loadError].filter(Boolean).map((text) => <Notice key={text} text={sentence(text!)} />)}
      {data?.stop ? <Notice tone="warn" text={t.automations.stopped(data.stop)} /> : null}
      {data !== undefined && <Motion motion={{ parts: data.movingParts?.length ?? 0, lock: data.lock }} onChange={reload} />}
      {data?.paused && (
        <Notice tone="warn" title={t.automations.paused} text={t.automations.pausedText} testID="automations.paused">
          {mayRun && <Button small title={t.automations.resume} busy={busy === 'resume'} onPress={() => act('resume', '/api/v1/automations/resume')} testID="automations.resume" />}
        </Notice>
      )}
      {data?.outputsOff && (
        <Notice tone="warn" title={t.automations.outputsOff} text={t.automations.outputsOffText}>
          {mayRun && (
            <Button
              small title={t.automations.outputsOn} busy={busy === 'outputs'} testID="automations.outputsOn"
              onPress={() => ask({
                title: t.automations.outputsOnAsk, text: t.motion.allowText, confirm: t.automations.outputsOn,
                onConfirm: () => act('outputs', '/api/v1/field_control/outputs', { off: false }),
              })}
            />
          )}
        </Notice>
      )}
      {(data?.notices ?? []).map((notice) => (
        <Notice key={notice.seq} tone={notice.warning ? 'warn' : 'brand'} text={sentence(notice.text)}>
          {mayStop && <Button small title={t.automations.dismiss} busy={busy === `notice${notice.seq}`} onPress={() => act(`notice${notice.seq}`, '/api/v1/field_control/dismiss', { seq: notice.seq })} />}
        </Notice>
      ))}
      {failing.length > 0 && (
        <Section title={t.automations.checks} note={t.automations.checksNote}>
          <List>
            {failing.map((check) => (
              <Row
                key={check.id} title={check.name} detail={sentence(check.problem ?? '')} testID={`check.${check.id}`}
                icon={check.ignored || check.onlyWarn ? 'warning' : 'cross'} iconTone={check.ignored || check.onlyWarn ? 'warn' : 'bad'}
                right={mayRun && !check.onlyWarn && (
                  <Button
                    small title={check.ignored ? t.automations.watch : t.automations.ignore} busy={busy === check.id}
                    label={`${check.ignored ? t.automations.watch : t.automations.ignore}: ${check.name}`}
                    onPress={() => (check.ignored
                      ? act(check.id, `/api/v1/field_control/checks/${encodeURIComponent(check.id)}/ignore`, { ignore: false })
                      : ask({
                        title: t.automations.ignoreAsk(check.name), text: sentence(check.problem ?? ''), confirm: t.automations.ignore,
                        onConfirm: () => act(check.id, `/api/v1/field_control/checks/${encodeURIComponent(check.id)}/ignore`, { ignore: true }),
                      }))}
                  />
                )}
              />
            ))}
          </List>
        </Section>
      )}
      {automations.length === 0
        ? <Empty text={t.automations.none} loading={loading && data === undefined} error={data ? null : error} onRetry={reload} />
        : (
          <Section title={t.titles.more.automations}>
            <List>
              {automations.map((one) => {
                const state = automationState(one);
                return (
                  <Row
                    key={one.id} title={one.name} detail={sentence(one.when)} value={state.text} valueTone={state.tone}
                    icon="automation" iconTone={one.off ? 'muted' : 'brand'} testID={`automation.${one.id}`}
                    onPress={() => router.push({ pathname: '/more/automation/[id]', params: { id: one.id } })}
                  />
                );
              })}
            </List>
          </Section>
        )}
      {data !== undefined && mayStop && (
        <View style={{ gap: space.s }}>
          {automations.length > 0 && !data.paused && (
            <Button title={t.automations.pause} busy={busy === 'pause'} onPress={() => act('pause', '/api/v1/automations/pause')} testID="automations.pause" />
          )}
          {!data.outputsOff && (
            <Button title={t.automations.turnOutputsOff} busy={busy === 'outputs'} onPress={() => act('outputs', '/api/v1/field_control/outputs', { off: true })} testID="automations.outputsOff" />
          )}
        </View>
      )}
      {mayDevices && (
        <>
          <Bound />
          <Button
            title={t.automations.change} icon="web" testID="automations.change"
            onPress={() => router.push({ pathname: '/more/web', params: { path: '/setup/automation', title: t.titles.more.automations } })}
          />
        </>
      )}
    </Screen>
  );
}

// The buttons that score and the lights that follow the match, which are set up on a page of their own.
function Bound() {
  const game = useLive('game');
  const { data } = useRequest<Bindings>((client) => client.get('/setup/bindings/state'), 'bindings', 10000);
  const inputs = data?.set.inputs ?? [];
  const outputs = data?.set.outputs ?? [];
  const problems = data?.problems?.length ?? 0;
  return (
    <>
      {data?.error ? <Notice text={sentence(data.error)} /> : null}
      {problems > 0 && <Notice tone="warn" text={t.automations.problems(problems)} />}
      {inputs.length > 0 && (
        <Section title={t.automations.inputs}>
          <List>
            {inputs.map((binding) => (
              <Row key={binding.id} title={sentence(actionText(game, binding.action)).slice(0, -1)} detail={t.automations.from(binding.device, binding.channel)} />
            ))}
          </List>
        </Section>
      )}
      {outputs.length > 0 && (
        <Section title={t.automations.outputs}>
          <List>
            {outputs.map((binding) => (
              <Row
                key={binding.id} title={`${binding.device}, ${binding.channel}`}
                detail={binding.on ? t.automations.on(binding.on) : binding.when ? t.automations.when(binding.when) : binding.value}
              />
            ))}
          </List>
        </Section>
      )}
      <Button
        title={t.automations.changeBound} icon="web" testID="automations.changeBound"
        onPress={() => router.push({ pathname: '/more/web', params: { path: '/setup/bindings', title: t.automations.inputsTitle } })}
      />
    </>
  );
}
