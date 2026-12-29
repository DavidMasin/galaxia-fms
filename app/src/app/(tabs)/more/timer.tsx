// The practice timer of normal mode, which every driver station shows. It does not enable any robot.

import { useEffect, useState } from 'react';
import { View } from 'react-native';
import { BigClock } from '@/components/practice-clock';
import { StopwatchRow } from '@/components/practice-rows';
import { Button, Choices, Empty, List, Notice, Screen, Txt, useAction } from '@/components/ui';
import { clockText } from '@/lib/clock';
import { useClient, useMay } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';
import { t as p } from '@/strings/app-practice';
import { space } from '@/theme';

interface TimerView {
  games: { id: string; name: string; phases: { name: string; duration: number }[] }[] | null;
  state: { game: string; running: boolean; startedAt: string; paused: number };
  now: string;
}

export default function PracticeTimer() {
  const client = useClient();
  const mayChange = useMay('field_mode');
  const { run, busy, error: actionError } = useAction();
  const [ahead, setAhead] = useState(0);
  const { data, error, loading, reload } = useRequest<TimerView>(async (c) => {
    const view = await c.get<TimerView>('/api/v1/field-app/timer');
    setAhead(new Date(view.now).getTime() - Date.now());
    return view;
  }, 'timer', 1500);
  const [, tick] = useState(0);
  useEffect(() => {
    const timer = setInterval(() => tick((n) => n + 1), 250);
    return () => clearInterval(timer);
  }, []);
  if (data === undefined) {
    return (
      <Screen id="timer">
        <Empty text="" loading={loading} error={error} onRetry={reload} />
        <List><StopwatchRow /></List>
      </Screen>
    );
  }
  const games = data.games ?? [];
  const game = games.find((candidate) => candidate.id === data.state.game) ?? games[0];
  const elapsed = data.state.running ? (Date.now() + ahead - new Date(data.state.startedAt).getTime()) / 1000 : data.state.paused;
  let left = elapsed;
  const phase = game?.phases.find((candidate) => {
    if (left < candidate.duration) {
      return true;
    }
    left -= candidate.duration;
    return false;
  });
  const act = (action: string, chosen = '') => run(action, async () => {
    await client.post('/api/v1/field-app/timer', { action, game: chosen });
    await reload();
  });
  return (
    <Screen id="timer" onRefresh={reload}>
      {(actionError ?? error) !== null && <Notice text={actionError ?? error ?? ''} />}
      <BigClock
        heading={phase?.name ?? t.timer.over} text={clockText(phase === undefined ? 0 : Math.ceil(phase.duration - left))}
        state={p.driverStops} testID="timer.clock"
      />
      {mayChange && (
        <View style={{ flexDirection: 'row', gap: space.m }}>
          <Button
            title={data.state.running ? t.timer.pause : t.timer.start} kind="primary" style={{ flex: 1 }} testID="timer.start"
            busy={busy === 'start' || busy === 'pause'} onPress={() => act(data.state.running ? 'pause' : 'start')}
          />
          <Button title={t.timer.reset} style={{ flex: 1 }} busy={busy === 'reset'} onPress={() => act('reset')} testID="timer.reset" />
        </View>
      )}
      {mayChange && games.length > 1 && (
        <Choices label={t.timer.game} choices={games} selected={game?.id} onSelect={(id) => act('game', id)} disabled={data.state.running} />
      )}
      <Txt variant="small" tone="muted">{t.timer.note}</Txt>
      <List><StopwatchRow /></List>
    </Screen>
  );
}
