import { router, Stack, useLocalSearchParams } from 'expo-router';
import { StyleSheet, View } from 'react-native';
import type { ApiMatch, ScoreChange } from '@/api/types';
import { Button, Empty, Figure, List, Notice, Panel, Pill, Row, Screen, Section, Txt, useAction } from '@/components/ui';
import { describeChange, leftToRight, formatNumber, stationId } from '@/lib/scoring';
import { timeOfDay } from '@/lib/words';
import { useClient, useLive, useMay } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';
import { radius, space, useColors } from '@/theme';

interface Computed {
  alliances: Record<string, {
    score: number; breakdown: { id: string; name: string; value: number }[]; rp: Record<string, number>; rpTotal: number;
  }>;
}
interface Detail { match: ApiMatch; computed: Computed | null; changes: ScoreChange[] }

export default function MatchDetail() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const colors = useColors();
  const client = useClient();
  const game = useLive('game');
  const mayRun = useMay('run_matches');
  const mayReview = useMay('review');
  const { run, busy, error } = useAction();
  const { data, error: loadError, loading, reload } = useRequest<Detail>((c) => c.get(`/api/v1/matches/${id}`), `match-${id}`);
  if (data === undefined || game === undefined) {
    return <Screen id="matchDetail"><Empty text="" loading={loading} error={loadError} onRetry={reload} /></Screen>;
  }
  const { match, computed, changes } = data;
  const names = new Map(game.rankingPoints.map((point) => [point.id, point.name]));
  return (
    <Screen id="matchDetail" onRefresh={reload}>
      <Stack.Screen options={{ title: match.longName }} />
      {loadError !== null && <Notice text={loadError} />}
      <View style={{ flexDirection: 'row', gap: space.m }}>
        {leftToRight(game).map((alliance) => (
          <View key={alliance.id} style={[styles.side, { backgroundColor: alliance.color }]}>
            <Txt variant="small" style={styles.white}>{alliance.name}</Txt>
            {match.result !== null && <Figure size={44} color="#ffffff">{match.result.scores[alliance.id] ?? 0}</Figure>}
            {(match.teams[alliance.id] ?? []).map((team, index) => (
              <Figure key={index} size={18} color="#ffffff">{team || '–'}</Figure>
            ))}
          </View>
        ))}
      </View>
      {match.result === null
        ? <Txt tone="muted" style={{ textAlign: 'center' }}>{t.event.scheduledAt(timeOfDay(match.time))}</Txt>
        : (
          <View style={{ alignItems: 'center' }}>
            <Pill
              tone="brand"
              text={match.result.winner === '' ? t.event.tie
                : t.event.won(game.alliances.find(({ id: one }) => one === match.result!.winner)?.name ?? match.result.winner)}
            />
          </View>
        )}
      {computed !== null && (
        <Section title={t.event.breakdown}>
          <Panel>
            {(computed.alliances[game.alliances[0].id]?.breakdown ?? []).map((part) => (
              <Compared
                key={part.id} name={part.name}
                values={leftToRight(game).map(({ id: one }) => (
                  computed.alliances[one]?.breakdown.find((other) => other.id === part.id)?.value
                ))}
              />
            ))}
            <View style={{ height: StyleSheet.hairlineWidth, backgroundColor: colors.line }} />
            {Object.keys(computed.alliances[game.alliances[0].id]?.rp ?? {}).map((point) => (
              <Compared
                key={point} name={t.event.rankingPoint(names.get(point) ?? point)}
                values={leftToRight(game).map(({ id: one }) => computed.alliances[one]?.rp[point])}
              />
            ))}
          </Panel>
        </Section>
      )}
      {error !== null && <Notice text={error} />}
      {mayRun && match.result !== null && (
        <Button
          title={t.event.showResult} icon="display" busy={busy !== null} testID="matchDetail.show"
          onPress={() => run('show', () => client.match('show_result', { MatchId: match.id }))}
        />
      )}
      {mayReview && match.result !== null && (
        <Button
          title={t.correct.open} icon="score" testID="matchDetail.correct"
          onPress={() => router.push({ pathname: '/event/correct/[id]', params: { id: match.id } })}
        />
      )}
      {match.result !== null && (
        <Section title={t.event.robotLogs}>
          <List>
            {game.alliances.flatMap((alliance) => (match.teams[alliance.id] ?? []).map((team, index) => {
              const station = stationId(game, alliance.id, index + 1);
              return team > 0 && (
                <Row
                  key={station} title={String(team)} detail={t.stop.position(alliance.name, String(index + 1))} icon="log" testID={`matchDetail.log.${station}`}
                  onPress={() => router.push({ pathname: '/event/robot', params: { match: match.id, station, team } })}
                />
              );
            }))}
          </List>
        </Section>
      )}
      {changes.length > 0 && (
        <Section title={t.event.changes}>
          <List>
            {changes.slice(-60).reverse().map((change) => (
              <Row
                key={change.seq} detail={change.source?.name}
                title={describeChange(game, change, (alliance, robot) => match.teams[alliance]?.[robot - 1] ?? 0)}
              />
            ))}
          </List>
        </Section>
      )}
    </Screen>
  );
}

function Compared({ name, values }: { name: string; values: (number | undefined)[] }) {
  return (
    <View style={styles.line}>
      <Txt style={styles.number}>{formatNumber(values[0]) || '0'}</Txt>
      <Txt variant="small" tone="muted" style={{ flex: 1, textAlign: 'center' }}>{name}</Txt>
      <Txt style={styles.number}>{formatNumber(values[1]) || '0'}</Txt>
    </View>
  );
}

const styles = StyleSheet.create({
  side: { flex: 1, borderRadius: radius.m, padding: space.l, alignItems: 'center', gap: 2 },
  white: { color: '#ffffff', fontWeight: '600' },
  line: { flexDirection: 'row', alignItems: 'center' },
  number: { width: 64, textAlign: 'center', fontWeight: '600', fontVariant: ['tabular-nums'] },
});
