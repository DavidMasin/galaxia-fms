import { router } from 'expo-router';
import { useState } from 'react';
import { Button, Choices, Field, Notice, Screen, useAction } from '@/components/ui';
import { useClient, useLive } from '@/store/session';
import { matchState } from '@/lib/clock';
import { t } from '@/strings';

export default function Timeout() {
  const client = useClient();
  const time = useLive('matchTime');
  const { run, busy, error } = useAction();
  const [minutes, setMinutes] = useState('8');
  const [description, setDescription] = useState('');
  const [next, setNext] = useState('');
  const possible = matchState(time) === 'pre';
  const start = async () => {
    const data = { DurationSec: Math.round(Number(minutes.replace(',', '.')) * 60), Description: description, NextMatchName: next };
    if (await run('timeout', () => client.match('timeout', data))) {
      router.back();
    }
  };
  return (
    <Screen id="match.timeout">
      {!possible && <Notice tone="warn" text={t.timeout.notNow} />}
      <Choices
        selected={minutes} onSelect={setMinutes} testID="timeout.preset"
        choices={['5', '8', '10', '15', '30'].map((id) => ({ id, name: t.timeout.minutes(id) }))}
      />
      <Field label={t.timeout.length} value={minutes} onChangeText={setMinutes} keyboardType="decimal-pad" testID="timeout.minutes" />
      <Field label={t.timeout.description} value={description} onChangeText={setDescription} placeholder={t.timeout.descriptionHint} />
      <Field label={t.timeout.next} value={next} onChangeText={setNext} />
      {error !== null && <Notice text={error} />}
      <Button
        title={t.timeout.start} kind="primary" onPress={start} busy={busy !== null} testID="timeout.start"
        disabled={!possible || !(Number(minutes.replace(',', '.')) > 0)}
      />
    </Screen>
  );
}
