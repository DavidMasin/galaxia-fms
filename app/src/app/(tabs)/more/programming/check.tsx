// "Check the robot": the field's lines about the robot, with what to do about each. It only reads.

import { Stack } from 'expo-router';
import { useState } from 'react';
import type { RobotCheck } from '@/api/types-app-robot';
import { Button, Empty, List, Notice, Panel, Row, Screen, Section, Txt, useAction } from '@/components/ui';
import { short } from '@/lib/access';
import { checkMark, loadCheck } from '@/lib/robot-tools';
import { sentence } from '@/lib/words';
import { useClient } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';
import { r } from '@/strings/app-robot';

export default function CheckRobot() {
  const client = useClient();
  const { run, busy, error: actionError } = useAction();
  const { data, error, loading, reload } = useRequest<RobotCheck | null>(loadCheck, 'robot-check', 2000);
  const [measured, setMeasured] = useState<RobotCheck | null>(null);
  const title = <Stack.Screen options={{ title: r.check.title }} />;
  if (data == null) {
    return (
      <Screen id="robotCheck">
        {title}
        <Empty text={r.check.older} loading={loading && data === undefined} error={data === null ? null : error} onRetry={reload} testID="robotCheck.none" />
      </Screen>
    );
  }
  // Of an old answer nothing is in order any more.
  const whole = checkMark(error !== null ? '' : data.state);
  const lines = data.lines ?? [];
  const unknown = data.notKnown ?? [];
  // What was measured closely says it for the lines of the link until the next measurement.
  return (
    <Screen id="robotCheck" onRefresh={reload}>
      {title}
      <Panel testID="robotCheck.whole">
        <Txt variant="title" tone={whole.tone}>{whole.word}</Txt>
        {error === null && data.words !== '' && <Txt>{sentence(data.words)}</Txt>}
        <Txt variant="small" tone="muted">{r.check.onlyReads}</Txt>
      </Panel>
      <Button
        title={r.check.measure} icon="radio" busy={busy !== null} testID="robotCheck.measure"
        onPress={() => run('measure', async () => {
          setMeasured(null);
          setMeasured(await loadCheck(client, true));
        })}
      />
      {(actionError ?? error) !== null && <Notice text={(actionError ?? error)!} testID="robotCheck.error" />}
      {measured !== null && <Notice tone={checkMark(measured.state).tone} title={r.check.measured} text={linkWords(measured)} testID="robotCheck.measured" />}
      {error === null && lines.length === 0 && unknown.length === 0 && <Empty text={r.check.none} testID="robotCheck.empty" />}
      {error === null && lines.length > 0 && (
        <List>
          {lines.map((line) => {
            const mark = checkMark(line.state);
            return (
              <Row
                key={line.id} title={line.name || line.id} icon={mark.icon} iconTone={mark.tone}
                detail={[line.state === 'ok' ? '' : mark.word, line.words, line.quote ? `“${short(line.quote, 200)}”` : '', line.fix ?? ''].filter(Boolean).map(sentence).join(' ')} testID={`robotCheck.${line.id}`}
              />
            );
          })}
        </List>
      )}
      {error === null && unknown.length > 0 && (
        <Section title={r.check.notKnown} note={r.check.notKnownNote}>
          <List>
            {unknown.map((line) => <Row key={line.id} title={line.name || line.id} detail={[line.words, line.quote ? `“${short(line.quote, 200)}”` : '', line.fix ?? ''].filter(Boolean).map(sentence).join(' ')} icon="circle" testID={`robotCheck.${line.id}`} />)}
          </List>
        </Section>
      )}
    </Screen>
  );
}

function linkWords(check: RobotCheck): string {
  const link = (check.lines ?? []).filter(({ id }) => ['radio', 'delay', 'lost'].includes(id));
  return link.map((line) => sentence(`${line.name || line.id}: ${line.words}`)).join(' ') || sentence(check.words) || t.programming.notKnown;
}
