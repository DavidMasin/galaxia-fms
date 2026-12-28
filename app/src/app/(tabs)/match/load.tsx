import { useState } from 'react';
import { MatchList } from '@/components/match-list';
import { Button, Notice, Screen, useAction } from '@/components/ui';
import { backToMatch } from '@/lib/back-to-match';
import { matchState } from '@/lib/clock';
import { useAsk } from '@/store/dialog';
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
      backToMatch();
    }
    setBusyId(undefined);
  };
  return (
    <Screen id="match.load">
      {waits && (
        <Notice tone="warn" text={t.practice.notNow} testID="load.notNow">
          <Button small title={t.practice.toMatch} onPress={backToMatch} style={{ alignSelf: 'flex-start' }} testID="load.toMatch" />
        </Notice>
      )}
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
