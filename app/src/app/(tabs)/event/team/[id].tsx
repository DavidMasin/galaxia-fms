import { router, Stack, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import type { ApiMatch, ApiTeam } from '@/api/types';
import { scoreOf, teamsOf } from '@/components/match-list';
import { Button, Empty, Field, Figure, List, Notice, Panel, Row, Screen, Section, Txt, useAction } from '@/components/ui';
import { timeOfDay } from '@/lib/words';
import { useAsk } from '@/store/dialog';
import { useClient, useLive, useMay } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';

type Editable = 'nickname' | 'name' | 'schoolName' | 'city' | 'stateProv' | 'country' | 'robotName';
const editable: Editable[] = ['nickname', 'name', 'schoolName', 'city', 'stateProv', 'country', 'robotName'];

export default function TeamScreen() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const client = useClient();
  const ask = useAsk();
  const game = useLive('game');
  const maySet = useMay('settings');
  const { run, busy, error: actionError } = useAction();
  const [changes, setChanges] = useState<Partial<Record<Editable, string>> | null>(null);
  const teams = useRequest<{ teams: ApiTeam[] }>((c) => c.get('/api/v1/teams'), 'teams');
  const matches = useRequest(async (c) => {
    const kinds = await Promise.all(['practice', 'qualification', 'playoff'].map(
      (kind) => c.get<{ matches: ApiMatch[] }>(`/api/v1/matches?type=${kind}`),
    ));
    return kinds.flatMap((kind) => kind.matches);
  }, 'all-matches');
  const team = teams.data?.teams.find((candidate) => String(candidate.id) === id);
  if (team === undefined) {
    return (
      <Screen id="team">
        <Empty text={t.teams.gone} loading={teams.loading} error={teams.data ? null : teams.error} onRetry={teams.reload} />
      </Screen>
    );
  }
  const order = game?.alliances.map((alliance) => alliance.id) ?? [];
  const own = (matches.data ?? []).filter((match) => Object.values(match.teams).flat().includes(team.id));
  const place = [team.schoolName, team.city, team.stateProv, team.country].filter(Boolean).join(', ');

  if (changes !== null) {
    return (
      <Screen id="team.edit">
        <Stack.Screen options={{ title: String(team.id) }} />
        {editable.map((key) => (
          <Field
            key={key} label={t.teams.fields[key]} value={changes[key] ?? team[key]} testID={`team.${key}`}
            onChangeText={(text) => setChanges({ ...changes, [key]: text })}
          />
        ))}
        {actionError !== null && <Notice text={actionError} />}
        <Button
          title={t.save} kind="primary" busy={busy === 'save'} testID="team.save"
          onPress={async () => {
            if (await run('save', () => client.request(`/api/v1/teams/${team.id}`, { method: 'PATCH', body: changes }))) {
              setChanges(null);
              teams.reload();
            }
          }}
        />
        <Button title={t.cancel} onPress={() => setChanges(null)} />
      </Screen>
    );
  }
  return (
    <Screen id="team" onRefresh={async () => Promise.all([teams.reload(), matches.reload()])}>
      <Stack.Screen options={{ title: String(team.id) }} />
      <Panel>
        <Figure size={36}>{team.id}</Figure>
        {team.nickname !== '' && <Txt variant="heading">{team.nickname}</Txt>}
        {place !== '' && <Txt tone="muted">{place}</Txt>}
        {team.robotName !== '' && <Txt variant="small" tone="muted">{t.teams.robot(team.robotName)}</Txt>}
      </Panel>
      {actionError !== null && <Notice text={actionError} />}
      <Section title={t.titles.event.matches}>
        {own.length === 0 ? <Empty text={t.event.noMatches} loading={matches.loading && !matches.data} error={matches.data ? null : matches.error} /> : (
          <List>
            {own.map((match) => (
              <Row
                key={match.id} title={match.longName} detail={teamsOf(match, order)}
                value={scoreOf(match, order) || timeOfDay(match.time)}
                onPress={() => router.push({ pathname: '/event/match/[id]', params: { id: match.id } })}
              />
            ))}
          </List>
        )}
      </Section>
      <Button
        title={t.logs.openTeam} icon="log"
        onPress={() => router.push({ pathname: '/more/web', params: { path: `/match_logs/team/${team.id}`, title: t.logs.ofTeam(String(team.id)) } })}
      />
      {maySet && <Button title={t.teams.edit} onPress={() => setChanges({})} testID="team.edit" />}
      {maySet && (
        <Button
          title={t.teams.delete} kind="danger" busy={busy === 'delete'} testID="team.delete"
          onPress={() => ask({
            title: t.teams.deleteAsk(team.id), confirm: t.teams.delete, danger: true,
            onConfirm: async () => {
              if (await run('delete', () => client.request(`/api/v1/teams/${team.id}`, { method: 'DELETE' }))) {
                router.back();
              }
            },
          })}
        />
      )}
    </Screen>
  );
}
