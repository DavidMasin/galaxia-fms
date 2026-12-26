// The controls with which a person scores the active game. Each is generated from the game's element and shows the
// field's value: a press asks the field for a change, and what is on the screen changes when the field says so.

import { useState } from 'react';
import { Pressable, ScrollView, StyleSheet, Text, View } from 'react-native';
import type { Clock, GameElement, GameView, RawValue, RealtimeScore } from '@/api/types';
import {
  counterTotal, editable, formatNumber, inGrid, needsPhase, type PanelSection, rawValue, selectedOption, timerSeconds,
} from '@/lib/scoring';
import { t } from '@/strings';
import { radius, space, useColors } from '@/theme';
import { haptics } from './haptics';
import { Icon } from './icon';
import { Button, Choices, Field, Figure, Panel, Section, Txt } from './ui';

export interface ScoreCommand {
  alliance: string;
  robot: number;
  element: string;
  op: string;
  value?: unknown;
  bucket?: string;
}

interface Shared {
  game: GameView;
  score: RealtimeScore | undefined;
  clock: Clock;
  role: 'scorer' | 'referee';
  locked: boolean;
  teamAt: (allianceId: string, robot: number) => number;
  send: (command: ScoreCommand) => void;
}

export function ScoreSections({ sections, ...shared }: Shared & { sections: PanelSection[] }) {
  return sections.map((section) => {
    const alliance = shared.game.alliances.find((candidate) => candidate.id === section.allianceId);
    const groups = [...new Set(section.elements.map((element) => element.group))];
    return (
      <Section key={section.allianceId} title={alliance?.name ?? t.score.fieldSection}>
        {groups.map((group) => (
          <Panel key={group} tint={alliance?.color}>
            {groups.length > 1 && <Txt variant="small" tone="muted" style={{ fontWeight: '600' }}>{group}</Txt>}
            <Group {...shared} allianceId={section.allianceId} elements={section.elements.filter((element) => element.group === group)} />
          </Panel>
        ))}
      </Section>
    );
  });
}

function Group({ elements, allianceId, ...shared }: Shared & { elements: GameElement[]; allianceId: string }) {
  const cells = elements.filter(inGrid);
  return elements.map((element) => {
    if (inGrid(element)) {
      return element === cells[0] ? <Grid key="grid" {...shared} cells={cells} allianceId={allianceId} /> : null;
    }
    const robots = element.scope === 'robot'
      ? Array.from({ length: shared.game.allianceSize }, (_, index) => index + 1) : [0];
    return (
      <View key={element.id} style={{ gap: space.s }}>
        <Txt variant="heading">{element.name}</Txt>
        {robots.map((robot) => (
          <Control
            key={robot} {...shared} element={element} allianceId={allianceId} robot={robot}
            label={robot === 0 ? '' : String(shared.teamAt(allianceId, robot) || t.score.robot(robot))}
          />
        ))}
      </View>
    );
  });
}

function Control({ element, allianceId, robot, label, ...shared }: Shared & {
  element: GameElement; allianceId: string; robot: number; label: string;
}) {
  const { game, score, clock, role, locked } = shared;
  const raw = rawValue(score, element, allianceId, robot);
  const enabled = score !== undefined && !locked && editable(game, element, role, clock);
  const [phase, setPhase] = useState<string | null>(null);
  const askPhase = needsPhase(element) && clock.state === 'post';
  const bucket = phase ?? (raw?.phase && element.phases.includes(raw.phase) ? raw.phase : element.phases.at(-1)!);
  const send = (op: string, value?: unknown) => {
    haptics.count();
    shared.send({
      alliance: allianceId, robot, element: element.id, op, ...(value !== undefined && { value }),
      ...(askPhase && { bucket }),
    });
  };
  const id = `score.${allianceId || 'field'}.${robot}.${element.id}`;
  return (
    <View style={{ gap: space.s }}>
      {label !== '' && <Figure size={18}>{label}</Figure>}
      <Widget {...{ element, raw, enabled, clock, send, id, bucket: askPhase ? bucket : null, name: `${label} ${element.name}`.trim() }} />
      {askPhase && element.phases.length > 1 && (
        <ScrollView horizontal showsHorizontalScrollIndicator={false}>
          <Choices
            label={t.score.phase} selected={bucket} onSelect={setPhase} disabled={!enabled}
            choices={element.phases.map((phaseId) => (
              { id: phaseId, name: game.phases.find((candidate) => candidate.id === phaseId)?.name ?? phaseId }
            ))}
          />
        </ScrollView>
      )}
    </View>
  );
}

function Widget({ element, raw, enabled, clock, send, id, bucket, name }: {
  element: GameElement; raw: RawValue | undefined; enabled: boolean; clock: Clock;
  send: (op: string, value?: unknown) => void; id: string; bucket: string | null; name: string;
}) {
  const [typed, setTyped] = useState<string | null>(null);
  const submit = () => {
    const value = Number((typed ?? '').replace(',', '.'));
    if (typed !== null && typed.trim() !== '' && !Number.isNaN(value)) {
      send('set', value);
    }
    setTyped(null);
  };
  switch (element.type) {
    case 'counter': {
      const total = counterTotal(raw);
      const here = bucket === null ? total : (raw?.counts?.[bucket] ?? 0);
      return (
        <View style={styles.counter}>
          <Step
            icon="minus" testID={`${id}.minus`} label={t.score.less(name)} onPress={() => send('decrement')}
            disabled={!enabled || here <= 0}
          />
          <Figure size={40} testID={`${id}.value`} style={{ flex: 1, textAlign: 'center' }}>
            {bucket === null ? total : t.score.of(here, total)}
          </Figure>
          <Step
            icon="plus" wide testID={`${id}.plus`} label={t.score.more(name)} onPress={() => send('increment')}
            disabled={!enabled || (element.max !== undefined && total >= element.max)}
          />
        </View>
      );
    }
    case 'boolean': {
      const on = raw?.bool === true;
      return <Toggle on={on} text={on ? t.yes : t.no} label={name} disabled={!enabled} testID={id} onPress={() => send('set', !on)} />;
    }
    case 'enum':
      return (
        <Choices
          testID={id} choices={element.options ?? []} selected={selectedOption(element, raw)} disabled={!enabled}
          onSelect={(option) => send('set', option)} label={name}
        />
      );
    case 'timer':
      return (
        <View style={styles.counter}>
          <Figure size={32} style={{ flex: 1 }}>{timerSeconds(raw, clock.matchTimeSec).toFixed(1)} s</Figure>
          {clock.state === 'post'
            ? <NumberInput {...{ typed, setTyped, submit, enabled, id }} value={raw?.seconds ?? 0} label={t.score.seconds} />
            : (
              <Button
                title={raw?.running ? t.score.stopTimer : t.score.startTimer} disabled={!enabled} testID={id}
                onPress={() => send(raw?.running ? 'timer_stop' : 'timer_start')} style={{ minWidth: 120 }}
              />
            )}
        </View>
      );
    default: {
      const value = raw?.number ?? 0;
      const step = element.step ?? 1;
      const clamp = (next: number) => Math.min(element.max ?? Infinity, Math.max(element.min ?? -Infinity, next));
      return (
        <View style={styles.counter}>
          <Step icon="minus" label={t.score.less(name)} disabled={!enabled || clamp(value - step) === value} onPress={() => send('set', clamp(value - step))} />
          <NumberInput {...{ typed, setTyped, submit, enabled, id }} value={value} label={element.unit ?? t.score.value} />
          <Step icon="plus" label={t.score.more(name)} disabled={!enabled || clamp(value + step) === value} onPress={() => send('set', clamp(value + step))} />
        </View>
      );
    }
  }
}

function NumberInput({ typed, setTyped, submit, enabled, value, label, id }: {
  typed: string | null; setTyped: (text: string | null) => void; submit: () => void; enabled: boolean; value: number;
  label: string; id: string;
}) {
  return (
    <View style={{ flex: 1 }}>
      <Field
        label={label} testID={id} value={typed ?? formatNumber(value)} onChangeText={setTyped} editable={enabled}
        keyboardType="numbers-and-punctuation" returnKeyType="done" onEndEditing={submit} selectTextOnFocus
      />
    </View>
  );
}

function Step({ icon, onPress, disabled, wide, testID, label }: {
  icon: 'plus' | 'minus'; onPress: () => void; disabled: boolean; wide?: boolean; testID?: string; label: string;
}) {
  const colors = useColors();
  return (
    <Pressable
      testID={testID} accessibilityRole="button" accessibilityLabel={label} accessibilityState={{ disabled }}
      disabled={disabled} onPressIn={onPress}
      style={({ pressed }) => [
        styles.step, { borderColor: wide ? colors.brandFill : colors.line2, flex: wide ? 1.6 : 1 },
        wide && { backgroundColor: colors.brandFill }, pressed && { opacity: 0.6 }, disabled && { opacity: 0.35 },
      ]}
    >
      <Icon name={icon} size={30} color={wide ? '#ffffff' : colors.text} />
    </Pressable>
  );
}

function Toggle({ on, text, label, disabled, onPress, testID }: {
  on: boolean; text: string; label: string; disabled: boolean; onPress: () => void; testID: string;
}) {
  const colors = useColors();
  return (
    <Pressable
      testID={testID} accessibilityRole="switch" accessibilityLabel={label} disabled={disabled}
      accessibilityState={{ checked: on, disabled }} onPress={onPress}
      style={({ pressed }) => [
        styles.toggle, { borderColor: on ? colors.brandFill : colors.line2 }, on && { backgroundColor: colors.brandFill },
        pressed && { opacity: 0.6 }, disabled && { opacity: 0.45 },
      ]}
    >
      <Text style={{ color: on ? '#ffffff' : colors.text, fontSize: 17, fontWeight: '600' }}>{text}</Text>
    </Pressable>
  );
}

// The elements a game places in rows and columns, drawn as the field's structure looks.
function Grid({ cells, allianceId, game, score, clock, role, locked, send }: Shared & {
  cells: GameElement[]; allianceId: string;
}) {
  const rows = [...new Set(cells.map((cell) => cell.row!))];
  const columns = [...new Set(cells.map((cell) => cell.column!))];
  return (
    <View style={{ gap: 6 }}>
      {rows.map((row) => (
        <View key={row} style={{ gap: 4 }}>
          <Txt variant="tiny" tone="muted">{row}</Txt>
          <View style={{ flexDirection: 'row', gap: 4 }}>
            {columns.map((column) => {
              const cell = cells.find((candidate) => candidate.row === row && candidate.column === column);
              const on = cell !== undefined && rawValue(score, cell, allianceId, 0)?.bool === true;
              return (
                <View key={column} style={{ flex: 1 }}>
                  {cell !== undefined && (
                    <Toggle
                      on={on} text={column} label={cell.name} testID={`score.${allianceId}.0.${cell.id}`}
                      disabled={score === undefined || locked || !editable(game, cell, role, clock)}
                      onPress={() => {
                        haptics.count();
                        send({ alliance: allianceId, robot: 0, element: cell.id, op: 'set', value: !on });
                      }}
                    />
                  )}
                </View>
              );
            })}
          </View>
        </View>
      ))}
    </View>
  );
}

const styles = StyleSheet.create({
  counter: { flexDirection: 'row', alignItems: 'center', gap: space.m },
  step: { minHeight: 72, borderRadius: radius.m, borderWidth: 1, alignItems: 'center', justifyContent: 'center' },
  toggle: {
    minHeight: 48, minWidth: 44, borderRadius: radius.s, borderWidth: 1, alignItems: 'center', justifyContent: 'center',
    paddingHorizontal: space.xs,
  },
});
