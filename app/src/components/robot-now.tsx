// The robot as it is now, by its own word, and what the programmers do around it: who has it, and marking a moment.

import { type ReactNode, useState } from 'react';
import { View } from 'react-native';
import { Button, Field, List, Notice, Panel, Pill, Row, Section, Txt, useAction } from '@/components/ui';
import { short } from '@/lib/access';
import { batteryNow, isFresh, lasted, robotState, type SeenRobot, valueText } from '@/lib/programming';
import { useNow } from '@/lib/use-now';
import { ago, sentence } from '@/lib/words';
import { useAsk } from '@/store/dialog';
import { useClient, useLive, useSession } from '@/store/session';
import { t } from '@/strings';
import { space } from '@/theme';

const alertTone = (level: string) => (level === 'error' ? 'bad' : level === 'warning' ? 'warn' : 'muted');

// children are the ways to the other screens. They stand above all that comes and goes, so that nothing moves them.
export function RobotPanel({ robot, reload, error, children }: {
  robot: SeenRobot; reload: () => Promise<void>; error: string | null; children: ReactNode;
}) {
  const now = useNow();
  const status = useLive('arenaStatus');
  const fresh = isFresh(robot, now);
  const state = robotState(robot, now);
  const battery = batteryNow(robot, now);
  const lines = robot.console?.slice(-12) ?? [];
  return (
    <>
      <Panel testID="programming.robot">
        <View style={{ flexDirection: 'row', alignItems: 'center', gap: space.m }}>
          <Txt variant="title" style={{ flex: 1 }}>{robot.team > 0 ? t.programming.team(robot.team) : t.programming.robot}</Txt>
          <Pill text={state.text} tone={state.tone} testID="programming.state" />
        </View>
        <Txt variant="small" tone="muted">
          {fresh ? t.programming.saysRobot : robot.resting ? sentence(t.programming.resting) : sentence(robot.problem || t.programming.oldText)}
        </Txt>
        {status?.DriverStationsInControl && <Txt variant="small">{t.programming.stopAtDriverStation}</Txt>}
      </Panel>
      {children}
      {error !== null && <Notice text={error} testID="programming.error" />}
      {fresh && robot.alerts?.map((alert) => <Notice key={alert.text} tone={alertTone(alert.level)} text={sentence(short(alert.text, 200))} />)}
      {fresh && robot.limits?.filter((limit) => limit.over).map((limit) => (
        <Notice key={limit.id} tone="warn" title={limit.name} text={['above', 'below'].includes(limit.kind) ? t.programming.limitNow(valueText({ value: limit.now }), String(limit.value)) : t.programming.look} />
      ))}
      <List>
        <Row
          title={t.programming.battery} icon="battery" testID="programming.battery"
          value={battery === null ? t.programming.notKnown : `${battery.toFixed(1)} V`} valueTone={battery === null ? 'muted' : 'normal'}
        />
        {robot.code !== null && (
          <Row
            title={t.programming.code} icon="computer" testID="programming.code" value={short(robot.code.version || robot.code.project || '', 14)}
            detail={[robot.code.branch, robot.code.changed ? t.programming.dirty : ''].filter(Boolean).join(', ')}
          />
        )}
        <Row
          title={t.programming.recordingNow} icon="film" testID="programming.recording"
          value={robot.recording === null ? t.no : fresh ? lasted(robot.recording.seconds) : t.programming.notKnown}
        />
      </List>
      <Mark robot={robot} reload={reload} fresh={fresh} />
      {robot.holder !== undefined && <Holder holder={robot.holder} reload={reload} />}
      {lines.length > 0 && (
        <Section title={t.programming.console}>
          <Panel testID="programming.console">
            {lines.map((line, index) => <Txt key={`${line.time} ${index}`} variant="tiny">{short(line.text, 300)}</Txt>)}
          </Panel>
        </Section>
      )}
    </>
  );
}

function Mark({ robot, reload, fresh }: { robot: SeenRobot; reload: () => Promise<void>; fresh: boolean }) {
  const client = useClient();
  const { run, busy, error } = useAction();
  const [words, setWords] = useState('');
  const [marked, setMarked] = useState<string | null>(null);
  const byHand = robot.recording?.byHand === true;
  const mark = async () => {
    setMarked(null);
    if (await run('mark', async () => {
      const { at } = await client.post<{ at: number }>('/api/v1/robot/marks', { text: words.trim() });
      setMarked(t.programming.markedAt(lasted(at)));
    })) {
      setWords('');
    }
  };
  return (
    <Section title={t.programming.mark} note={t.programming.markNote}>
      <Field label={t.programming.markWords} value={words} onChangeText={setWords} maxLength={120} testID="programming.mark.text" />
      <Button title={t.programming.mark} icon="flag" busy={busy === 'mark'} testID="programming.mark" onPress={mark} />
      <Button
        small title={byHand ? t.programming.recordEnd : t.programming.record} busy={busy === 'record'} disabled={!byHand && !fresh} testID="programming.record"
        onPress={() => run('record', async () => {
          await client.post('/api/v1/robot/record', { on: !byHand });
          await reload();
        })}
      />
      {/* Below the buttons, which must not move as somebody presses again. */}
      {error !== null && <Notice text={error} testID="programming.mark.error" />}
      {marked !== null && error === null && <Notice tone="good" text={marked} testID="programming.marked" />}
    </Section>
  );
}

function Holder({ holder, reload }: { holder: SeenRobot['holder']; reload: () => Promise<void> }) {
  const client = useClient();
  const ask = useAsk();
  const { account } = useSession();
  const { run, busy, error } = useAction();
  const [note, setNote] = useState('');
  const me = account?.name || account?.username || '';
  const mine = holder != null && holder.name === me;
  const set = (name: string) => run('holder', async () => {
    await client.post('/api/v1/robot/holder', { name, note: name === '' ? '' : note.trim() });
    setNote('');
    await reload();
  });
  return (
    <Section title={t.programming.holder} note={t.programming.holderNote}>
      <List>
        <Row
          title={holder ? t.programming.has(short(holder.name)) : t.programming.nobody} icon="person" iconTone={holder ? 'brand' : 'muted'} testID="programming.holder"
          detail={holder ? [short(holder.note, 100), t.programming.since(ago(holder.since))].filter(Boolean).join(', ') : ''}
        />
      </List>
      {me !== '' && !mine && <Field label={t.programming.doing} value={note} onChangeText={setNote} maxLength={80} testID="programming.holder.note" />}
      {me !== '' && (
        <Button
          title={mine ? t.programming.giveBack : holder ? t.programming.takeOver(short(holder.name, 20)) : t.programming.take} busy={busy === 'holder'} testID="programming.holder.set"
          onPress={() => (holder && !mine ? ask({
            title: t.programming.takeOverAsk(short(holder.name)), text: t.programming.takeOverText, confirm: t.programming.take, onConfirm: () => set(me),
          }) : set(mine ? '' : me))}
        />
      )}
      {error !== null && <Notice text={error} />}
    </Section>
  );
}
