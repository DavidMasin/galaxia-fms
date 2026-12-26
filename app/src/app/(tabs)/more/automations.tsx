// What the field does by itself: which button scores what, and which light shows what.

import { router } from 'expo-router';
import { Button, Empty, List, Notice, Row, Screen, Section } from '@/components/ui';
import { sentence } from '@/lib/words';
import { useLive } from '@/store/session';
import { useRequest } from '@/store/use-request';
import type { GameView } from '@/api/types';
import { t } from '@/strings';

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
  const game = useLive('game');
  const { data, error, loading, reload } = useRequest<Bindings>((client) => client.get('/setup/bindings/state'), 'bindings', 10000);
  const inputs = data?.set.inputs ?? [];
  const outputs = data?.set.outputs ?? [];
  const problems = data?.problems?.length ?? 0;
  return (
    <Screen id="automations" onRefresh={reload}>
      {data?.error ? <Notice text={sentence(data.error)} /> : null}
      {problems > 0 && <Notice tone="warn" text={t.automations.problems(problems)} />}
      {inputs.length + outputs.length === 0 && (
        <Empty text={t.automations.none} loading={loading && data === undefined} error={data ? null : error} onRetry={reload} />
      )}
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
        title={t.automations.change} icon="web" testID="automations.change"
        onPress={() => router.push({ pathname: '/more/web', params: { path: '/setup/bindings', title: t.titles.more.automations } })}
      />
    </Screen>
  );
}
