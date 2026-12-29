// A new stopwatch: it starts when one sensor says so and stops at another.

import { router } from 'expo-router';
import { useState } from 'react';
import { Button, Empty, Field, List, Notice, Row, Screen, Section, useAction } from '@/components/ui';
import { loadBench, triggerKey } from '@/lib/bench';
import { useClient } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';

export default function NewStopwatch() {
  const client = useClient();
  const { run, busy, error: actionError } = useAction();
  const [name, setName] = useState('');
  const [picked, setPicked] = useState<{ start?: string; stop?: string }>({});
  const { data, error, loading, reload } = useRequest(loadBench, 'bench-triggers');
  const triggers = data?.triggers ?? [];
  if (triggers.length === 0) {
    return <Screen id="stopwatch"><Empty text={t.bench.none} loading={loading && data === undefined} error={data ? null : error} onRetry={reload} /></Screen>;
  }
  const part = (key: string | undefined) => {
    const { device, channel, off } = triggers.find((trigger) => triggerKey(trigger) === key)!;
    return { device, channel, off };
  };
  return (
    <Screen id="stopwatch">
      <Field label={t.bench.stopwatchName} value={name} onChangeText={setName} maxLength={40} testID="stopwatch.name" />
      {(['start', 'stop'] as const).map((end) => (
        <Section key={end} title={end === 'start' ? t.bench.startsWhen : t.bench.stopsWhen}>
          <List>
            {triggers.map((trigger) => {
              const key = triggerKey(trigger);
              const on = picked[end] === key;
              return (
                <Row
                  key={key} title={trigger.text || key} icon={on ? 'check' : 'circle'} iconTone={on ? 'brand' : 'muted'} chevron={false}
                  testID={`stopwatch.${end}.${key}`} onPress={() => setPicked((now) => ({ ...now, [end]: key }))}
                />
              );
            })}
          </List>
        </Section>
      ))}
      <Button
        title={t.save} kind="primary" busy={busy === 'save'} disabled={name.trim() === '' || !picked.start || !picked.stop} testID="stopwatch.save"
        onPress={async () => {
          if (await run('save', () => client.post('/api/v1/bench/stopwatches', {
            id: '', name: name.trim(), start: part(picked.start), stop: part(picked.stop), longestSec: 60,
          }))) {
            router.back();
          }
        }}
      />
      {actionError !== null && <Notice text={actionError} testID="stopwatch.error" />}
    </Screen>
  );
}
