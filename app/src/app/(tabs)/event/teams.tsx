import { router } from 'expo-router';
import { useState } from 'react';
import type { ApiTeam } from '@/api/types';
import { Button, Empty, Field, List, Notice, Row, Screen, useAction } from '@/components/ui';
import { useClient, useMay } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';

export default function Teams() {
  const client = useClient();
  const maySet = useMay('settings');
  const { run, busy, error: addError } = useAction();
  const [search, setSearch] = useState('');
  const { data, error, loading, reload } = useRequest<{ teams: ApiTeam[] }>((c) => c.get('/api/v1/teams'), 'teams');
  const wanted = search.trim().toLowerCase();
  const teams = (data?.teams ?? []).filter((team) => (
    wanted === '' || String(team.id).startsWith(wanted) || team.nickname.toLowerCase().includes(wanted)
  ));
  const number = Number(wanted);
  const isNew = maySet && Number.isInteger(number) && number > 0 && data !== undefined && !data.teams.some((team) => team.id === number);
  return (
    <Screen id="teams" onRefresh={reload}>
      <Field label={t.teams.search} value={search} onChangeText={setSearch} autoCorrect={false} testID="teams.search" />
      {isNew && (
        <Button
          title={t.teams.add(number)} icon="plus" busy={busy !== null} testID="teams.add"
          onPress={async () => {
            if (await run('add', () => client.post('/api/v1/teams', { id: number }))) {
              setSearch('');
              router.push({ pathname: '/event/team/[id]', params: { id: number } });
            }
          }}
        />
      )}
      {addError !== null && <Notice text={addError} />}
      {teams.length === 0
        ? <Empty text={t.teams.none} loading={loading && data === undefined} error={data ? null : error} onRetry={reload} />
        : (
          <List>
            {teams.map((team) => (
              <Row
                key={team.id} testID={`team.${team.id}`} title={`${team.id}  ${team.nickname}`}
                detail={[team.city, team.country].filter(Boolean).join(', ')}
                onPress={() => router.push({ pathname: '/event/team/[id]', params: { id: team.id } })}
              />
            ))}
          </List>
        )}
    </Screen>
  );
}
