import { useState } from 'react';
import { View } from 'react-native';
import type { ApiMatch } from '@/api/types';
import { leftToRight } from '@/lib/scoring';
import { count, timeOfDay } from '@/lib/words';
import { useLive } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';
import { space } from '@/theme';
import { Choices, Empty, Field, List, Row } from './ui';

export type MatchKind = 'practice' | 'qualification' | 'playoff';

const kindOfNumber: Record<number, MatchKind> = { 1: 'practice', 2: 'qualification', 3: 'playoff' };

export function teamsOf(match: ApiMatch, order: string[]): string {
  return order.map((alliance) => (match.teams[alliance] ?? []).map((team) => team || '–').join(' ')).join('  ·  ');
}

export function scoreOf(match: ApiMatch, order: string[]): string {
  const scores = match.result?.scores;
  return scores === undefined ? '' : order.map((id) => scores[id] ?? 0).join(' : ');
}

// The matches of one kind, to look at or to load.
export function MatchList({ onChoose, busyId, onlyOpen = false, onlyPlayed = false }: {
  onChoose: (match: ApiMatch) => void; busyId?: number; onlyOpen?: boolean; onlyPlayed?: boolean;
}) {
  const game = useLive('game');
  const onField = useLive('matchLoad')?.Match;
  const [chosen, setChosen] = useState<MatchKind | null>(null);
  const [team, setTeam] = useState('');
  const kind = chosen ?? kindOfNumber[onField?.Type ?? 0] ?? 'practice';
  const { data, error, loading, reload } = useRequest(
    (client) => client.get<{ matches: ApiMatch[] }>(`/api/v1/matches?type=${kind}`), `matches-${kind}`, 10000,
  );
  const order = game === undefined ? [] : leftToRight(game).map((alliance) => alliance.id);
  const wanted = team.trim();
  const matches = (data?.matches ?? []).filter((match) => (
    (!onlyOpen || match.status === 'scheduled') && (!onlyPlayed || match.result !== null) &&
    (wanted === '' || Object.values(match.teams).flat().some((number) => String(number) === wanted))
  ));
  return (
    <View style={{ gap: space.l }}>
      <Choices
        testID="matches.kind" selected={kind} onSelect={setChosen}
        choices={(['practice', 'qualification', 'playoff'] as const).map((id) => ({ id, name: t.event.kinds[id] }))}
      />
      {(data?.matches.length ?? 0) > 6 && (
        <Field label={t.event.filterTeam} value={team} onChangeText={setTeam} keyboardType="number-pad" testID="matches.team" />
      )}
      {matches.length === 0
        ? <Empty text={onlyOpen ? t.event.noOpenMatches : t.event.noMatches} loading={loading && !data} error={data ? null : error} onRetry={reload} />
        : (
          <List>
            {matches.map((match) => {
              const now = match.id === onField?.Id && match.id !== 0;
              const score = scoreOf(match, order);
              return (
                <Row
                  key={match.id} testID={`match.${match.shortName}`} title={match.longName} detail={teamsOf(match, order)}
                  value={busyId === match.id ? t.loading : now ? t.event.onField : score || timeOfDay(match.time)}
                  valueTone={now ? 'brand' : score ? 'normal' : 'muted'} onPress={() => onChoose(match)}
                />
              );
            })}
          </List>
        )}
      {matches.length > 20 && <Empty text={count(matches.length, t.event.matchWord, t.event.matchesWord)} />}
    </View>
  );
}
