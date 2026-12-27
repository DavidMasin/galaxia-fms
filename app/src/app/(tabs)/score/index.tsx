import { router } from 'expo-router';
import { useEffect, useState } from 'react';
import { ClockPanel } from '@/components/match';
import { Empty, Field, List, Notice, Row, Screen, Section } from '@/components/ui';
import { panelsOf } from '@/lib/scoring';
import { useLive, useMay, useSession } from '@/store/session';
import { t } from '@/strings';

export default function ScoreScreen() {
  const game = useLive('game');
  const scoring = useLive('scoringStatus');
  const { account } = useSession();
  const mayScore = useMay('score');
  const mayReferee = useMay('referee');
  const [name, setName] = useState('');
  useEffect(() => setName(account?.name ?? ''), [account?.name]);

  return (
    <Screen id="score">
      <ClockPanel />
      {!mayScore && !mayReferee && <Notice tone="muted" text={t.score.viewOnly} />}
      {game === undefined && <Empty text="" loading />}
      {game !== undefined && mayScore && (
        <Section title={t.score.panels} note={t.score.panelsNote}>
          <List>
            {panelsOf(game).map((panel) => {
              const status = scoring?.PositionStatuses[panel.id];
              const alliance = panel.alliances.length === 1 ? game.alliances.find(({ id }) => id === panel.alliances[0]) : undefined;
              return (
                <Row
                  key={panel.id} testID={`panel.${panel.id}`} title={panel.name}
                  detail={panel.groups.length > 0 ? panel.groups.join(', ') : alliance?.name}
                  value={!status || status.NumPanels === 0 ? '' : status.Ready ? t.score.committed : t.score.people(status.NumPanels)}
                  valueTone={status?.Ready ? 'good' : 'muted'}
                  onPress={() => router.push({ pathname: '/score/[panel]', params: { panel: panel.id } })}
                />
              );
            })}
          </List>
        </Section>
      )}
      {mayReferee && (
        <Section title={t.score.referees}>
          <List>
            <Row
              title={t.score.head} detail={t.score.headDetail} icon="flag" testID="referee.head"
              onPress={() => router.push('/score/referee')}
            />
            <Row
              title={t.score.line} detail={t.score.lineDetail} icon="flag" testID="referee.line"
              onPress={() => router.push({ pathname: '/score/referee', params: { line: name.trim() || t.score.line } })}
            />
          </List>
          <Field label={t.score.lineName} value={name} onChangeText={setName} maxLength={30} testID="referee.name" />
        </Section>
      )}
    </Screen>
  );
}
