import { router } from 'expo-router';
import { useState } from 'react';
import { MatchList } from '@/components/match-list';
import { Button, Notice, Screen, useAction } from '@/components/ui';
import { useAsk } from '@/store/dialog';
import { useClient } from '@/store/session';
import { t } from '@/strings';

export default function LoadMatch() {
  const client = useClient();
  const ask = useAsk();
  const { run, error } = useAction();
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
      {error !== null && <Notice text={error} />}
      <Button title={t.match.loadTest} onPress={() => load(0)} testID="match.loadTest" />
      <MatchList
        busyId={busyId}
        onChoose={(match) => (match.status === 'scheduled'
          ? load(match.id)
          : ask({
            title: t.match.replayAsk(match.longName), text: t.match.replayText, confirm: t.match.replay,
            onConfirm: () => load(match.id),
          }))}
      />
    </Screen>
  );
}
