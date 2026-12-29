// Letting a new computer in to the robot. The code comes first: whoever lets one in has to have read it on that computer's
// own screen, as its name and address say nothing about whose it is.

import { useState } from 'react';
import type { WaitingComputer } from '@/api/types';
import { FieldError } from '@/api/client';
import { Button, Choices, Empty, Figure, List, Notice, Panel, Row, Screen, Section, Txt, useAction } from '@/components/ui';
import { moment, short } from '@/lib/access';
import { endsOf, loadComputers, mayAnswer } from '@/lib/programming';
import { ago, sentence } from '@/lib/words';
import { useAsk } from '@/store/dialog';
import { useClient, useMay, useSession } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';

export default function Computers() {
  const client = useClient();
  const ask = useAsk();
  const { field } = useSession();
  const mayLetIn = useMay('let_in');
  const { run, busy, error: actionError } = useAction();
  const [chosen, setChosen] = useState<Record<string, string>>({});
  const [said, setSaid] = useState<string | null>(null);
  const { data, error, loading, reload } = useRequest(async (c) => (mayLetIn ? loadComputers(c) : null), `computers-${mayLetIn}`, 2000);
  if (data == null) {
    return (
      <Screen id="computers" onRefresh={reload}>
        <Empty text={mayLetIn ? t.computers.older : t.errors.notAllowed} loading={loading && data === undefined} error={data === null ? null : error} onRetry={reload} testID="computers.none" />
      </Screen>
    );
  }
  const path = (key: string) => `/api/v1/computers/${encodeURIComponent(key)}`;
  const answer = async (key: string, body: unknown, done: string | null) => {
    setSaid(null);
    if (await run(key, async () => {
      await client.post(path(key), body);
      await reload();
    })) {
      setSaid(done);
    }
  };
  const letIn = (one: WaitingComputer) => {
    const name = short(one.name || one.address);
    const ends = endsOf(one, chosen[one.key]);
    ask({
      title: t.computers.letInAsk(name), text: sentence(one.text), confirm: t.computers.letIn,
      points: [t.computers.same(short(one.code)), t.computers.until[ends]],
      // The code that was on the screen, so that the field can refuse if the computer has another one by now.
      onConfirm: () => answer(one.key, { letIn: true, ends, code: one.code }, t.computers.done(name)),
    });
  };
  // The field says itself what is lost, as it may be the computer that drives the robot now.
  const takeOff = (key: string, name: string) => run(key, async () => {
    setSaid(null);
    try {
      await client.post(path(key), { letIn: false });
      await reload();
    } catch (failure) {
      if (!(failure instanceof FieldError) || failure.status !== 400) {
        throw failure;
      }
      ask({
        title: t.computers.takeOffAsk(name), text: failure.message, confirm: t.computers.takeOff, danger: true,
        onConfirm: () => answer(key, { letIn: false, confirm: true }, null),
      });
    }
  });
  const waiting = data.waiting ?? [];
  const computers = data.computers ?? [];
  const address = `http://${(field?.host ?? '').split(':')[0]}:8770/join`;
  return (
    <Screen id="computers" onRefresh={reload}>
      {data.simulated && <Notice tone="muted" text={t.computers.simulated} />}
      {(actionError ?? error) !== null && <Notice text={(actionError ?? error)!} testID="computers.error" />}
      {said !== null && actionError === null && <Notice tone="good" text={said} testID="computers.said" />}
      <Section title={t.computers.waiting}>
        {waiting.length === 0 && <Empty text={t.computers.noneWaiting} testID="computers.noneWaiting" />}
        {waiting.map((one) => {
          const name = short(one.name || one.address);
          const station = (one.wants ?? []).includes('field_mode');
          return (
            <Panel key={one.key} testID={`computers.waiting.${one.key}`}>
              <Txt variant="heading">{name}</Txt>
              <Txt variant="small" tone="muted">{[one.address, ago(one.since)].filter(Boolean).join(', ')}</Txt>
              {one.code.trim() === '' ? <Txt>{t.computers.noCode}</Txt> : (
                <>
                  <Txt variant="small">{t.computers.read}</Txt>
                  <Figure size={34} label={t.computers.codeLabel(one.code)} testID={`computers.code.${one.key}`}>{short(one.code)}</Figure>
                </>
              )}
              <Txt>{sentence(one.text)}</Txt>
              {!one.mayLetIn && <Notice tone="warn" text={sentence(one.why) || t.errors.notAllowed} />}
              {mayAnswer(one) && (
                <>
                  {station ? <Txt variant="small" tone="muted">{t.computers.station}</Txt> : (
                    <Choices
                      label={t.computers.howLong} selected={endsOf(one, chosen[one.key]) || 'never'} testID={`computers.ends.${one.key}`}
                      choices={[{ id: 'week', name: t.ends.week }, { id: 'tonight', name: t.ends.tonight }, { id: 'never', name: t.computers.never }]}
                      onSelect={(id) => setChosen((now) => ({ ...now, [one.key]: id === 'never' ? '' : id }))}
                    />
                  )}
                  <Button title={t.computers.letIn} kind="primary" busy={busy === one.key} testID={`computers.letIn.${one.key}`} onPress={() => letIn(one)} />
                </>
              )}
              <Button
                small title={t.computers.refuse} disabled={busy !== null} testID={`computers.refuse.${one.key}`}
                onPress={() => ask({
                  title: t.computers.refuseAsk(name), text: t.computers.refuseText, confirm: t.computers.refuse, danger: true,
                  onConfirm: () => answer(one.key, { letIn: false }, t.computers.refused),
                })}
              />
            </Panel>
          );
        })}
      </Section>
      <Section title={t.computers.how}>
        <Panel testID="computers.how">
          {t.computers.steps(address).map((step, index) => <Txt key={step} variant="small">{`${index + 1}. ${step}`}</Txt>)}
        </Panel>
      </Section>
      <Section title={t.computers.let}>
        {computers.length === 0 ? <Empty text={t.computers.noneLet} /> : (
          <List>
            {computers.map((one) => (
              <Row
                key={one.key} title={short(one.name || one.address)} icon="computer" testID={`computers.let.${one.key}`}
                detail={[
                  one.here ? t.computers.here : t.computers.away, one.state, one.list === 'waiting' ? t.computers.listWaiting : '',
                  one.until ? t.ends.until(moment(one.until)) : '',
                ].filter(Boolean).join(', ')}
                right={<Button small kind="danger" title={t.computers.takeOff} busy={busy === one.key} testID={`computers.takeOff.${one.key}`} onPress={() => takeOff(one.key, short(one.name || one.address))} />}
              />
            ))}
          </List>
        )}
      </Section>
    </Screen>
  );
}
