import { router } from 'expo-router';
import { useState } from 'react';
import { MatchList } from '@/components/match-list';
import { Button, Notice, Screen, useAction } from '@/components/ui';
import { useAsk } from '@/store/dialog';
import { matchState } from '@/lib/clock';
import { useClient, useLive } from '@/store/session';
import { t } from '@/strings';

export default function LoadMatch() {
  const client = useClient();
  const ask = useAsk();
  const { run, error } = useAction();
  // Loading takes the score of a match that is not committed yet away, without a word.
  const waits = matchState(useLive('matchTime')) === 'post';
  const [busyId, setBusyId] = useState<number>();
  const load = async (id: number) => {
    setBusyId(id);
    if (await run('load', () => client.match('load', { MatchId: id }))) {
      router.dismissTo('/match');
    }
    setBusyId(undefined);
  };
  return (
    <Screen id="match.load">
      {waits && <Notice tone="warn" text={t.practice.notNow} testID="load.notNow" />}
      {error !== null && <Notice text={error} />}
      <Button title={t.match.loadTest} disabled={waits} onPress={() => load(0)} testID="match.loadTest" />
      <MatchList
        busyId={busyId}
        onChoose={(match) => (waits ? undefined : match.status === 'scheduled'
          ? load(match.id)
          : ask({
            title: t.match.replayAsk(match.longName), text: t.match.replayText, confirm: t.match.replay,
            onConfirm: () => load(match.id),
          }))}
      />
    </Screen>
  );
}
