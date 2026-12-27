import { Stack, useLocalSearchParams } from 'expo-router';
import { useKeepAwake } from 'expo-keep-awake';
import { Changes } from '@/components/changes';
import { ClockPanel } from '@/components/match';
import { ScoreSections } from '@/components/score-controls';
import { Button, Empty, Notice, Screen } from '@/components/ui';
import { panelSections, panelsOf } from '@/lib/scoring';
import { useAsk } from '@/store/dialog';
import { usePanel } from '@/store/use-panel';
import { t } from '@/strings';

export default function ScorePanel() {
  useKeepAwake();
  const { panel: id } = useLocalSearchParams<{ panel: string }>();
  const connection = usePanel(`/panels/scoring/${encodeURIComponent(id)}/websocket`);
  const ask = useAsk();
  const { game, clock, connected, committed, message } = connection;
  if (game === undefined) {
    return <Screen id="scorePanel"><Empty text="" loading /></Screen>;
  }
  const panel = panelsOf(game).find((candidate) => candidate.id === id);
  const sections = panel === undefined ? [] : panelSections(game, panel);
  return (
    <Screen id="scorePanel">
      <Stack.Screen options={{ title: panel?.name ?? t.tabs.score }} />
      <ClockPanel compact />
      {message !== null && <Notice text={message} testID="score.message" />}
      {sections.length === 0 ? <Empty text={t.score.nothing} /> : (
        <>
          <ScoreSections
            sections={sections} role="scorer" locked={committed || !connected} game={game} score={connection.score}
            clock={clock} teamAt={connection.teamAt} send={connection.sendScore}
          />
          <Changes panel={connection} sections={sections} />
          <Button
            title={committed ? t.score.committed : t.score.commit} kind="primary" testID="score.commit"
            disabled={committed || !connected || clock.state !== 'post'}
            onPress={() => ask({
              title: t.score.commitAsk(panel!.name), text: t.score.commitText, confirm: t.score.commit,
              onConfirm: () => {
                connection.send('commitMatch');
                connection.setCommitted(true);
              },
            })}
          />
        </>
      )}
    </Screen>
  );
}
