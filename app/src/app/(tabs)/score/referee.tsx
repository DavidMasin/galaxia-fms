// The referee's panel. The head referee calls fouls, gives cards, reviews and commits; a line referee calls fouls,
// corrects their own and says when they are done.

import { useKeepAwake } from 'expo-keep-awake';
import { Stack, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { Pressable, StyleSheet, Text, View } from 'react-native';
import type { Alliance, Foul, GameView } from '@/api/types';
import { Changes } from '@/components/changes';
import { haptics } from '@/components/haptics';
import { ClockPanel } from '@/components/match';
import { ScoreSections } from '@/components/score-controls';
import { Button, Choices, Empty, Figure, List, Notice, Panel, Row, Screen, Section, Txt } from '@/components/ui';
import { leftToRight, nextCard, panelsOf, refereeSections, stationId } from '@/lib/scoring';
import { useAsk } from '@/store/dialog';
import { useLive } from '@/store/session';
import { type PanelConnection, usePanel } from '@/store/use-panel';
import { t } from '@/strings';
import { radius, space, useColors } from '@/theme';

export default function Referee() {
  useKeepAwake();
  const { line } = useLocalSearchParams<{ line?: string }>();
  const head = line === undefined;
  const panel = usePanel(`/panels/referee/websocket${head ? '' : `?hr=false&name=${encodeURIComponent(line)}`}`);
  const scoring = useLive('scoringStatus');
  const ask = useAsk();
  const [done, setDone] = useState(false);
  const { game, clock, connected } = panel;
  if (game === undefined) {
    return <Screen id="referee"><Empty text="" loading /></Screen>;
  }
  const after = clock.state === 'post';
  const during = clock.state === 'running' || after;
  const sections = head ? refereeSections(game) : [];

  const waiting = scoring === undefined ? [] : panelsOf(game).flatMap(({ id, name }) => {
    const status = scoring.PositionStatuses[id];
    return !status || status.Ready ? [] : [status.NumPanels === 0 ? t.referee.nobodyAt(name)
      : t.match.waiting(name, status.NumPanelsReady, status.NumPanels)];
  });
  if (scoring?.LineReferees && !scoring.LineReferees.Ready) {
    waiting.push(t.match.waiting(t.referee.lineReferees, scoring.LineReferees.NumPanelsReady, scoring.LineReferees.NumPanels));
  }

  return (
    <Screen id="referee" wide>
      <Stack.Screen options={{ title: head ? t.score.head : line }} />
      <ClockPanel compact />
      {panel.message !== null && <Notice text={panel.message} testID="referee.message" />}
      <Section title={t.referee.fouls} note={during ? undefined : t.referee.foulsLater}>
        <View style={styles.columns}>
          {leftToRight(game).map((alliance) => (
            <View key={alliance.id} style={{ flex: 1, gap: space.s }}>
              {game.foulTypes.map((foul) => (
                <FoulButton
                  key={foul.id} alliance={alliance} name={foul.name} points={foul.points} disabled={!during || !connected}
                  testID={`foul.${alliance.id}.${foul.id}`}
                  onPress={() => panel.send('foul', { alliance: alliance.id, type: foul.id })}
                />
              ))}
            </View>
          ))}
        </View>
        <Button title={t.referee.mark} icon="film" disabled={clock.state !== 'running' || !connected} onPress={() => panel.send('mark')} testID="referee.mark" />
      </Section>
      <Fouls panel={panel} game={game} mine={head ? null : line} />
      {head && <Cards panel={panel} game={game} after={after} />}
      {head && sections.length > 0 && (
        <ScoreSections
          sections={sections} role="referee" locked={!connected} game={game} score={panel.score} clock={clock}
          teamAt={panel.teamAt} send={panel.sendScore}
        />
      )}
      {head && <Changes panel={panel} sections={sections} />}
      {head && after && (
        <Section title={t.match.after}>
          <View style={styles.columns}>
            <Button title={t.match.signalVolunteers} style={{ flex: 1 }} onPress={() => panel.send('signalVolunteers')} testID="referee.volunteers" />
            <Button title={t.match.signalReset} style={{ flex: 1 }} onPress={() => panel.send('signalReset')} testID="referee.reset" />
          </View>
          <Button
            title={t.match.commit} kind="primary" testID="referee.commit" disabled={!connected}
            onPress={() => ask({
              title: t.match.commitAsk(panel.load?.Match.LongName ?? ''), text: t.match.commitText, points: waiting,
              confirm: t.match.commit, onConfirm: () => panel.send('commitAndPost'),
            })}
          />
        </Section>
      )}
      {!head && after && (
        <Button
          title={done ? t.referee.saidDone : t.referee.done} kind="primary" disabled={done || !connected} testID="referee.done"
          onPress={() => {
            panel.send('done');
            setDone(true);
          }}
        />
      )}
    </Screen>
  );
}

function FoulButton({ alliance, name, points, disabled, onPress, testID }: {
  alliance: Alliance; name: string; points: number; disabled: boolean; onPress: () => void; testID: string;
}) {
  const colors = useColors();
  const color = disabled ? colors.faint : '#ffffff';
  return (
    <Pressable
      testID={testID} accessibilityRole="button" accessibilityLabel={t.referee.foulBy(name, alliance.name)}
      accessibilityState={{ disabled }} disabled={disabled}
      onPress={() => {
        haptics.heavy();
        onPress();
      }}
      style={({ pressed }) => [
        styles.foul, { backgroundColor: disabled ? 'transparent' : alliance.color, borderColor: disabled ? colors.line : alliance.color },
        pressed && { opacity: 0.65 },
      ]}
    >
      <Text style={[styles.foulText, { color }]}>{name}</Text>
      <Text style={[styles.foulSide, { color }]}>{points > 0 ? t.referee.byWorth(alliance.name, points) : t.referee.by(alliance.name)}</Text>
    </Pressable>
  );
}

function Fouls({ panel, game, mine }: { panel: PanelConnection; game: GameView; mine: string | null }) {
  const [open, setOpen] = useState<number | null>(null);
  const fouls = game.alliances.flatMap((alliance) => (
    (panel.score?.alliances[alliance.id]?.state?.fouls ?? []).map((foul) => ({
      alliance, foul, calledBy: panel.changes.find(({ change }) => change.seq === foul.id)?.change.source?.name ?? '',
    }))
  )).sort((a, b) => b.foul.id - a.foul.id);
  if (fouls.length === 0) {
    return null;
  }
  const update = (alliance: Alliance, foul: Foul, changes: Partial<{ robot: number; rule: string; type: string }>) => (
    panel.send('foul', {
      alliance: alliance.id, update: foul.id, type: foul.type, robot: foul.robot ?? 0, rule: foul.rule ?? '', ...changes,
    })
  );
  return (
    <Section title={t.referee.called}>
      {fouls.map(({ alliance, foul, calledBy }) => {
        const type = game.foulTypes.find((candidate) => candidate.id === foul.type);
        const rule = game.rules.find((candidate) => candidate.id === foul.rule);
        const team = foul.robot ? panel.teamAt(alliance.id, foul.robot) || t.score.robot(foul.robot) : t.referee.noRobot;
        const mayEdit = mine === null || calledBy === '' || calledBy === mine;
        const expanded = open === foul.id;
        return (
          <Panel key={foul.id} tint={alliance.color} style={{ padding: 0, gap: 0 }} testID={`called.${foul.id}`}>
            <Row
              title={`${type?.name ?? foul.type}, ${team}`} chevron={false}
              detail={[rule && `${rule.id} ${rule.name}`, calledBy].filter(Boolean).join(' · ') || t.referee.addDetail}
              onPress={mayEdit ? () => setOpen(expanded ? null : foul.id) : undefined} value={expanded ? t.close : ''}
            />
            {expanded && (
              <View style={{ padding: space.l, paddingTop: 0, gap: space.m }}>
                <Choices
                  label={t.referee.robot} selected={String(foul.robot ?? 0)} testID={`called.${foul.id}.robot`}
                  onSelect={(robot) => update(alliance, foul, { robot: Number(robot) })}
                  choices={[{ id: '0', name: t.referee.noRobot }, ...Array.from({ length: game.allianceSize }, (_, index) => ({
                    id: String(index + 1), name: String(panel.teamAt(alliance.id, index + 1) || t.score.robot(index + 1)),
                  }))]}
                />
                <Choices
                  label={t.referee.type} selected={foul.type} onSelect={(next) => update(alliance, foul, { type: next })}
                  choices={game.foulTypes}
                />
                <Choices
                  label={t.referee.rule} selected={foul.rule ?? ''} onSelect={(next) => update(alliance, foul, { rule: next })}
                  choices={game.rules.filter((candidate) => !candidate.foul || candidate.foul === foul.type)
                    .map((candidate) => ({ id: candidate.id, name: `${candidate.id} ${candidate.name}` }))}
                />
                <Button
                  title={t.referee.removeFoul} kind="danger" testID={`called.${foul.id}.remove`}
                  onPress={() => {
                    setOpen(null);
                    panel.send('foul', { alliance: alliance.id, remove: foul.id });
                  }}
                />
              </View>
            )}
          </Panel>
        );
      })}
    </Section>
  );
}

// After the match a press steps through the cards; before and during it, it takes a robot out of the match.
function Cards({ panel, game, after }: { panel: PanelConnection; game: GameView; after: boolean }) {
  const colors = useColors();
  const ask = useAsk();
  const status = useLive('arenaStatus');
  const playoff = panel.load?.Match.Type === 3;
  return (
    <Section title={after ? t.referee.cards : t.referee.robots} note={after ? t.referee.cardsNote : t.referee.robotsNote}>
      {game.alliances.map((alliance, index) => {
        const cards = panel.score?.alliances[alliance.id]?.state?.cards ?? {};
        const whole = after && playoff;
        const places = whole ? [0] : Array.from({ length: game.allianceSize }, (_, place) => place + 1);
        return (
          <View key={alliance.id} style={styles.columns}>
            {places.map((place) => {
              const station = stationId(game, alliance.id, place);
              const team = panel.load?.Teams[station];
              const carried = playoff
                ? [panel.load?.PlayoffRedAllianceYellowCard, panel.load?.PlayoffBlueAllianceYellowCard][index] === true
                : team?.YellowCard === true;
              const current = whole ? (Object.values(cards).find(Boolean) ?? '') : (cards[place] ?? '');
              const card = game.cards.find((candidate) => candidate.id === current);
              const bypassed = status?.AllianceStations[station]?.Bypass === true;
              const title = whole
                ? t.referee.alliance([panel.load?.Match.PlayoffRedAlliance, panel.load?.Match.PlayoffBlueAlliance][index] ?? 0)
                : String(team?.Id ?? '–');
              const press = () => {
                if (after) {
                  panel.send('card', { alliance: alliance.id, robot: place, card: nextCard(game, current, carried) });
                } else if (bypassed || !team) {
                  panel.send('toggleBypass', station);
                } else {
                  ask({
                    title: t.station.bypassAsk(team.Id), text: t.station.bypassAskText, confirm: t.referee.disable,
                    danger: true, onConfirm: () => panel.send('toggleBypass', station),
                  });
                }
              };
              const state = after ? (card?.name ?? (carried ? t.referee.carried : t.referee.noCard))
                : bypassed ? t.referee.disabled : t.referee.inMatch;
              return (
                <Pressable
                  key={place} testID={`card.${station}`} onPress={press} disabled={!panel.connected} accessibilityRole="button"
                  accessibilityLabel={`${alliance.name} ${title}, ${state}`}
                  style={({ pressed }) => [
                    styles.card, { backgroundColor: card?.color ?? colors.panel, borderColor: alliance.color },
                    pressed && { opacity: 0.65 },
                  ]}
                >
                  <Figure size={20} color={card === undefined ? colors.text : '#0b1013'}>{title}</Figure>
                  <Txt variant="tiny" tone="muted" style={card !== undefined && { color: '#0b1013', fontWeight: '600' }}>{state}</Txt>
                </Pressable>
              );
            })}
          </View>
        );
      })}
    </Section>
  );
}

const styles = StyleSheet.create({
  columns: { flexDirection: 'row', gap: space.m },
  foul: {
    minHeight: 76, borderWidth: 1, borderRadius: radius.m, alignItems: 'center', justifyContent: 'center', padding: space.s,
  },
  foulText: { fontSize: 18, fontWeight: '700', textAlign: 'center' },
  foulSide: { fontSize: 13, textAlign: 'center' },
  card: {
    flex: 1, minHeight: 64, borderRadius: radius.m, borderWidth: 2, alignItems: 'center', justifyContent: 'center',
    padding: space.xs,
  },
});
