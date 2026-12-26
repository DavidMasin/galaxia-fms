import { router } from 'expo-router';
import { View } from 'react-native';
import { ClockPanel } from '@/components/match';
import { List, Row, Screen, Section } from '@/components/ui';
import { count } from '@/lib/words';
import { useLive, useMay } from '@/store/session';
import { leftToRight } from '@/lib/scoring';
import { t } from '@/strings';
import { space } from '@/theme';

export default function EventScreen() {
  const game = useLive('game');
  const posted = useLive('scorePosted');
  const queue = useLive('practiceQueue');
  const status = useLive('eventStatus');
  const mayReview = useMay('review');
  const last = posted !== undefined && posted.match.Id > 0 ? posted : undefined;
  const waiting = queue?.Entries?.length ?? 0;
  return (
    <Screen id="event">
      <ClockPanel compact />
      {status?.EarlyLateMessage ? <Row title={status.EarlyLateMessage} icon="timer" detail={status.CycleTime} /> : null}
      {last !== undefined && game !== undefined && (
        <Section title={t.event.lastResult}>
          <List>
            <Row
              title={last.match.LongName} testID="event.last"
              value={leftToRight(game).map(({ id }) => last.alliances[id]?.score ?? 0).join(' : ')} valueTone="normal"
              onPress={() => router.push({ pathname: '/event/match/[id]', params: { id: last.match.Id } })}
            />
          </List>
        </Section>
      )}
      <View style={{ gap: space.l }}>
        <List>
          <Row title={t.titles.event.matches} icon="event" testID="event.matches" onPress={() => router.push('/event/matches')} />
          <Row title={t.titles.event.rankings} icon="list" testID="event.rankings" onPress={() => router.push('/event/rankings')} />
          <Row title={t.titles.event.alliances} icon="trophy" testID="event.alliances" onPress={() => router.push('/event/alliances')} />
          <Row title={t.titles.event.teams} icon="teams" testID="event.teams" onPress={() => router.push('/event/teams')} />
        </List>
        <List>
          <Row
            title={t.titles.event.queue} icon="queue" testID="event.queue"
            value={waiting > 0 ? count(waiting, t.queue.team, t.queue.teams) : ''} onPress={() => router.push('/event/queue')}
          />
          <Row title={t.titles.event.logs} icon="log" testID="event.logs" onPress={() => router.push('/event/logs')} />
          {mayReview && (
            <Row
              title={t.event.review} icon="web" testID="event.review"
              onPress={() => router.push({ pathname: '/more/web', params: { path: '/match_review', title: t.event.review } })}
            />
          )}
        </List>
      </View>
    </Screen>
  );
}
