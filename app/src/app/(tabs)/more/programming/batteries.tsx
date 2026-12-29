// The robot's batteries: which one is in it, told by a press or by the code on its label.

import { useIsFocused } from 'expo-router';
import { Stack, router, useLocalSearchParams } from 'expo-router';
import { useEffect, useRef, useState } from 'react';
import type { Batteries as All } from '@/api/types-app-robot';
import { Button, Empty, List, Notice, Panel, Row, Screen, Section, Txt, useAction } from '@/components/ui';
import { short } from '@/lib/access';
import { batteryDetail, inHand, loadBatteries } from '@/lib/robot-tools';
import { ago, sentence } from '@/lib/words';
import { useAsk } from '@/store/dialog';
import { useClient } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';
import { r } from '@/strings/app-robot';

export default function Batteries() {
  const client = useClient();
  const ask = useAsk();
  const { run, busy, error: actionError } = useAction();
  const [said, setSaid] = useState<string | null>(null);
  const { data, error, loading, reload } = useRequest<All | null>(loadBatteries, 'batteries', 5000);
  const { scanned } = useLocalSearchParams<{ scanned?: string }>();
  const focused = useIsFocused();
  const send = async (body: unknown, done: string | null) => {
    setSaid(null);
    if (await run('current', async () => {
      await client.post('/api/v1/batteries/current', body);
      await reload();
    })) {
      setSaid(done);
    }
  };
  const putIn = (id: string, name: string) => ask({
    title: r.batteries.ask(short(name)), confirm: r.batteries.yes, onConfirm: () => send({ battery: id }, r.batteries.done(short(name))),
  });
  // A label that was read asks the same question as a press, once.
  const asked = useRef('');
  const known = scanned === undefined ? undefined : data?.batteries?.find(({ id }) => id === scanned);
  const latest = useRef(putIn);
  useEffect(() => {
    latest.current = putIn;
  });
  useEffect(() => {
    if (focused && known !== undefined && asked.current !== known.id) {
      asked.current = known.id;
      router.setParams({ scanned: undefined });
      latest.current(known.id, known.name);
    }
    if (scanned === undefined) {
      asked.current = '';
    }
  }, [focused, known, scanned]);
  const title = <Stack.Screen options={{ title: r.batteries.title }} />;
  if (data == null) {
    return (
      <Screen id="batteries">
        {title}
        <Empty text={r.batteries.older} loading={loading && data === undefined} error={data === null ? null : error} onRetry={reload} testID="batteries.none" />
      </Screen>
    );
  }
  const { current, question, advice, next } = data;
  const all = inHand(data.batteries);
  const guess = question?.guess ? all.find(({ id }) => id === question.guess) : undefined;
  return (
    <Screen id="batteries" onRefresh={reload}>
      {title}
      <Panel testID="batteries.current">
        <Txt variant="small" tone="muted">{r.batteries.current}</Txt>
        <Txt variant="title">{current ? short(current.name, 40) : r.batteries.nobodySaid}</Txt>
        {current && (
          <Txt variant="small" tone="muted">
            {[r.batteries.since(ago(current.since)), current.by ?? '', current.low ? r.batteries.lowest(current.low.toFixed(1)) : ''].filter(Boolean).join(', ')}
          </Txt>
        )}
        {(advice?.level === 'now' || advice?.level === 'soon') && (
          <Txt tone={advice.level === 'now' ? 'bad' : 'warn'} style={{ fontWeight: '600' }} testID="batteries.advice">{sentence(advice.words) || r.batteries.change[advice.level]}</Txt>
        )}
        {next && <Txt variant="small">{`${r.batteries.next(short(next.name, 40))}. ${sentence(next.words)}`}</Txt>}
      </Panel>
      {question && (
        <Panel testID="batteries.question">
          <Txt>{sentence(question.words)}</Txt>
          {guess !== undefined && <Button title={r.batteries.isIt(short(guess.name))} busy={busy !== null} testID="batteries.guess" onPress={() => send({ battery: guess.id }, r.batteries.done(short(guess.name)))} />}
          {question.kind === 'changed' && <Button title={r.batteries.same} disabled={busy !== null} testID="batteries.same" onPress={() => send({ same: true }, null)} />}
        </Panel>
      )}
      {all.length > 0 && <Button title={r.batteries.scan} icon="scan" testID="batteries.scan" onPress={() => router.push('/more/programming/battery-scan')} />}
      {(actionError ?? error) !== null && <Notice text={(actionError ?? error)!} testID="batteries.error" />}
      {said !== null && actionError === null && <Notice tone="good" text={said} testID="batteries.said" />}
      {all.length === 0 ? <Empty text={r.batteries.none} testID="batteries.empty" /> : (
        <Section title={r.batteries.all}>
          <List>
            {all.map((battery) => (
              <Row
                key={battery.id} title={short(battery.name, 40)} detail={batteryDetail(battery)} icon={battery.inRobot ? 'check' : 'battery'} iconTone={battery.inRobot ? 'brand' : 'muted'}
                value={battery.inRobot ? r.batteries.current : ''} chevron={false} testID={`battery.${battery.id}`}
                onPress={battery.inRobot || busy !== null ? undefined : () => putIn(battery.id, battery.name)}
              />
            ))}
          </List>
        </Section>
      )}
    </Screen>
  );
}
