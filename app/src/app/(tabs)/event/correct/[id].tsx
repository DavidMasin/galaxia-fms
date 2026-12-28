// Corrects the score of a match that is over. What is changed stays on the phone, with the field counting what it
// would come to, until it is saved; the field then notes each change with the name of who made it.

import { router, Stack, useLocalSearchParams } from 'expo-router';
import { useCallback, useEffect, useRef, useState } from 'react';
import { View } from 'react-native';
import { type FieldClient, FieldError, messageOf } from '@/api/client';
import type { ApiMatch, GameView } from '@/api/types';
import { ScoreSections } from '@/components/score-controls';
import { Button, Choices, Empty, Figure, List, Notice, Panel, Row, Screen, Section, Txt, useAction } from '@/components/ui';
import {
  addFoul, applyChange, asScore, changeAlliance, editableState, sameState, type StoredState,
} from '@/lib/correct';
import { leftToRight, panelSections } from '@/lib/scoring';
import { useAsk } from '@/store/dialog';
import { useClient, useLive } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';
import { space } from '@/theme';

interface Detail { match: ApiMatch & { result: (ApiMatch['result'] & { gameId?: string }) | null }; state?: unknown; changes: unknown[] }
interface Summary { alliances: { id: string; score: string }[]; errors: string[] | null }

const over = { state: 'post', phaseIndex: -1, matchTimeSec: 0 };

// The field answers its form with a page, or by sending the browser on to one. Neither says for certain that it saved,
// so the result is read again.
async function save(client: FieldClient, id: string, before: number, state: StoredState): Promise<void> {
  const now = await client.get<Detail>(`/api/v1/matches/${id}`);
  if (now.changes.length !== before) {
    throw new FieldError(0, t.correct.changedMeanwhile);
  }
  try {
    await client.request(`/match_review/${id}/edit`, { method: 'POST', form: { stateJson: JSON.stringify(state) }, timeoutMs: 15000 });
  } catch (error) {
    if (!(error instanceof FieldError) || error.status === 0 || error.status >= 400) {
      throw error;
    }
  }
  if ((await client.get<Detail>(`/api/v1/matches/${id}`)).changes.length === before) {
    throw new FieldError(0, t.correct.notSaved);
  }
}

export default function CorrectResult() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const game = useLive('game');
  const { data, error, loading, reload } = useRequest<Detail>((client) => client.get(`/api/v1/matches/${id}`), `correct-${id}`);
  if (data === undefined || game === undefined) {
    return <Screen id="correct"><Empty text="" loading={loading} error={error} onRetry={reload} /></Screen>;
  }
  if (data.match.result === null) {
    return <Screen id="correct"><Empty text={t.correct.noResult} /></Screen>;
  }
  if (data.match.result.gameId !== undefined && data.match.result.gameId !== game.id) {
    return (
      <Screen id="correct">
        <Notice tone="muted" text={t.correct.otherGame}>
          <Button
            title={t.correct.page} icon="web" testID="correct.page"
            onPress={() => router.replace({ pathname: '/more/web', params: { path: '/match_review' } })}
          />
        </Notice>
      </Screen>
    );
  }
  // Coming back to the screen loads the result again; what somebody has changed here meanwhile must not go with it.
  return <Editor key={id} id={id} game={game} loaded={data} />;
}

function Editor({ id, game, loaded }: { id: string; game: GameView; loaded: Detail }) {
  const client = useClient();
  const ask = useAsk();
  const { run, busy, error } = useAction();
  const [detail] = useState(loaded);
  const { match } = detail;
  const [stored] = useState(() => editableState(game, detail.state));
  const [state, setState] = useState(stored);
  const [scores, setScores] = useState<Record<string, string>>({});
  const [problem, setProblem] = useState<string | null>(null);
  const turn = useRef(0);
  const changed = !sameState(stored, state);

  const count = useCallback(async (wanted: StoredState) => {
    const mine = ++turn.current;
    try {
      const summary = await client.post<Summary>(`/match_review/${id}/summary`, wanted);
      if (mine === turn.current) {
        setScores(Object.fromEntries(summary.alliances.map((alliance) => [alliance.id, alliance.score])));
        setProblem((summary.errors ?? []).join('\n') || null);
      }
    } catch (failure) {
      if (mine === turn.current) {
        setScores({});
        setProblem(messageOf(failure));
      }
    }
  }, [client, id]);
  useEffect(() => {
    const timer = setTimeout(() => count(state), 200);
    return () => clearTimeout(timer);
  }, [count, state]);

  const order = leftToRight(game);
  const teamAt = (alliance: string, robot: number) => match.teams[alliance]?.[robot - 1] ?? 0;
  const before = order.map((alliance) => match.result?.scores[alliance.id] ?? 0).join(' : ');
  const after = order.map((alliance) => scores[alliance.id] ?? '–').join(' : ');
  const sections = panelSections(game, { id: '', name: '', alliances: [], groups: [] });
  return (
    <Screen id="correct" wide>
      <Stack.Screen options={{ title: match.longName }} />
      <Panel style={{ alignItems: 'center' }}>
        <Txt variant="small" tone={changed ? 'warn' : 'muted'}>{changed ? t.correct.unsaved : t.correct.now}</Txt>
        <Figure size={40} testID="correct.score">{after}</Figure>
        <Txt variant="small" tone="muted">{order.map((alliance) => alliance.name).join(' : ')}</Txt>
        {changed && <Txt variant="small" tone="muted" testID="correct.before">{t.correct.was(before)}</Txt>}
      </Panel>
      {problem !== null && <Notice tone="warn" text={problem} testID="correct.problem" />}
      <ScoreSections
        sections={sections} role="referee" locked={busy !== null} game={game} score={asScore(state)} clock={over} teamAt={teamAt}
        send={(change) => setState((now) => applyChange(game, now, change))}
      />
      {order.map((alliance) => {
        const own = state.alliances[alliance.id];
        return (
          <Section key={alliance.id} title={t.correct.foulsOf(alliance.name)}>
            {own.fouls.length === 0 ? <Txt variant="small" tone="muted">{t.correct.noFouls}</Txt> : (
              <List>
                {own.fouls.map((foul) => {
                  const name = game.foulTypes.find((type) => type.id === foul.type)?.name ?? foul.type;
                  return (
                    <Row
                      key={foul.id} title={name}
                      detail={[foul.robot ? String(teamAt(alliance.id, foul.robot) || t.score.robot(foul.robot)) : '', foul.rule].filter(Boolean).join(' · ')}
                      right={(
                        <Button
                          small kind="danger" title={t.remove} label={t.correct.removeFoul(name)} testID={`correct.foul.${foul.id}.remove`}
                          onPress={() => setState((now) => changeAlliance(now, alliance.id, {
                            fouls: now.alliances[alliance.id].fouls.filter((other) => other.id !== foul.id),
                          }))}
                        />
                      )}
                    />
                  );
                })}
              </List>
            )}
            <View style={{ flexDirection: 'row', flexWrap: 'wrap', gap: space.s }}>
              {game.foulTypes.map((type) => (
                <Button
                  key={type.id} small icon="plus" title={type.name} label={`${t.correct.addFoul(type.name)}, ${alliance.name}`}
                  testID={`correct.foul.${alliance.id}.${type.id}`} onPress={() => setState((now) => addFoul(now, alliance.id, type.id))}
                />
              ))}
            </View>
          </Section>
        );
      })}
      {game.cards.length > 0 && order.map((alliance) => (
        <Section key={alliance.id} title={`${t.correct.cards}, ${alliance.name}`}>
          <Panel tint={alliance.color}>
            {Array.from({ length: game.allianceSize }, (_, index) => index + 1).map((robot) => {
              const name = String(teamAt(alliance.id, robot) || t.score.robot(robot));
              return (
                <View key={robot} style={{ gap: space.s }}>
                  <Figure size={18}>{name}</Figure>
                  <Choices
                    label={t.correct.cardOf(name)} selected={state.alliances[alliance.id].cards[robot] ?? ''}
                    choices={[{ id: '', name: t.referee.noCard }, ...game.cards]}
                    onSelect={(card) => setState((now) => changeAlliance(now, alliance.id, {
                      cards: { ...now.alliances[alliance.id].cards, [robot]: card },
                    }))}
                  />
                </View>
              );
            })}
            <Txt variant="small" style={{ fontWeight: '600' }}>{t.correct.disqualified}</Txt>
            <Choices
              label={t.correct.disqualified} selected={state.alliances[alliance.id].disqualified ? 'yes' : 'no'}
              choices={[{ id: 'no', name: t.no }, { id: 'yes', name: t.yes }]}
              onSelect={(choice) => setState((now) => changeAlliance(now, alliance.id, { disqualified: choice === 'yes' }))}
            />
          </Panel>
        </Section>
      ))}
      {error !== null && <Notice text={error} testID="correct.error" />}
      <Button
        title={t.correct.save} kind="primary" busy={busy === 'save'} disabled={!changed} testID="correct.save"
        onPress={() => ask({
          title: t.correct.saveAsk(match.longName), text: t.correct.saveText(before, after), confirm: t.correct.save,
          onConfirm: async () => {
            if (await run('save', () => save(client, id, detail.changes.length, state))) {
              router.back();
            }
          },
        })}
      />
      <Button title={t.correct.startOver} disabled={!changed || busy !== null} onPress={() => setState(stored)} testID="correct.startOver" />
    </Screen>
  );
}
