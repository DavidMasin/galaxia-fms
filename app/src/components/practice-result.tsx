// The end of a run: how it went, whether it was the driver's best, and a note on it.

import { useRef, useState } from 'react';
import { View } from 'react-native';
import type { PracticeRunWithDrill } from '@/api/types-app-practice';
import type { PracticeRun } from '@/api/types';
import type { Result, Standing } from '@/lib/practice-results';
import { sentence } from '@/lib/words';
import { t } from '@/strings/app-practice';
import { space } from '@/theme';
import { Button, Field, Figure, Notice, Panel, Pill, Txt } from './ui';

export function resultText({ value, unit, text }: Pick<Result, 'value' | 'unit' | 'text'>): string {
  return text ?? (unit === 'points' ? t.points(value) : unit === 'count' ? t.times(value)
    : unit === 'seconds' ? t.secondsLong(value.toFixed(2)) : String(value));
}

// Nothing in it can be pressed: the finger that counted the last cycle may still come down.
export function ResultPanel({ title, standing, run, lines, testID }: {
  title: string; standing: Standing | null; run: PracticeRun; lines: string[]; testID: string;
}) {
  const words = (run as PracticeRunWithDrill).standing?.words;
  const best = standing?.best ?? null;
  const against = words ?? (best === null ? '' : standing?.isBest ? t.beaten(resultText(best)) : t.bestSoFar(resultText(best)));
  return (
    <Panel testID={testID} style={{ gap: space.s }}>
      <View style={{ flexDirection: 'row', alignItems: 'center', gap: space.m }}>
        <Txt variant="heading" style={{ flex: 1 }}>{title}</Txt>
        {standing?.isBest && <Pill text={t.best} tone="good" testID={`${testID}.best`} />}
      </View>
      {standing !== null && <Figure size={40} testID={`${testID}.result`}>{resultText(standing.result)}</Figure>}
      {against !== '' && <Txt testID={`${testID}.against`}>{sentence(against)}</Txt>}
      {lines.filter(Boolean).map((line) => <Txt key={line} variant="small" tone="muted">{line}</Txt>)}
    </Panel>
  );
}

// onSave says whether the note was kept. What was typed stays until it is.
export function QuickNote({ note, onSave, disabled, busy, error, testID }: {
  note: string; onSave: (note: string) => Promise<boolean> | boolean; disabled?: boolean; busy?: boolean; error?: string | null; testID: string;
}) {
  const [typed, setTyped] = useState<string | null>(null);
  const latest = useRef('');
  if (typed === null) {
    return (
      <View style={{ gap: space.s }}>
        {note !== '' && <Txt variant="small" testID={`${testID}.text`}>{note}</Txt>}
        <Button title={note === '' ? t.addNote : t.changeNote} testID={testID} onPress={() => {
          latest.current = note;
          setTyped(note);
        }} />
      </View>
    );
  }
  return (
    <View style={{ gap: space.s }}>
      <Field
        label={t.note} hint={t.noteHint} value={typed} multiline maxLength={200} autoFocus testID={`${testID}.field`}
        onChangeText={(text) => {
          latest.current = text;
          setTyped(text);
        }}
      />
      <Button
        title={t.noteSave} kind="primary" busy={busy} disabled={disabled} testID={`${testID}.save`}
        // Dictation can still bring its last word while the button is pressed.
        onPress={async () => await onSave(latest.current.replace(/\s+/g, ' ').trim()) && setTyped(null)}
      />
      {error != null && <Notice text={error} testID={`${testID}.error`} />}
    </View>
  );
}
