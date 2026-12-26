import { router } from 'expo-router';
import { useState } from 'react';
import { MatchList } from '@/components/match-list';
import { Button, Field, Screen, Section } from '@/components/ui';
import { t } from '@/strings';

export default function Logs() {
  const [team, setTeam] = useState('');
  const openTeam = () => router.push({
    pathname: '/more/web', params: { path: `/match_logs/team/${Number(team)}`, title: t.logs.ofTeam(team) },
  });
  return (
    <Screen id="logs">
      <Section note={t.logs.teamNote}>
        <Field label={t.logs.team} value={team} onChangeText={setTeam} keyboardType="number-pad" onSubmitEditing={openTeam} testID="logs.team" />
        <Button title={t.logs.openTeam} disabled={!(Number(team) > 0)} onPress={openTeam} testID="logs.open" />
      </Section>
      <MatchList onChoose={(match) => router.push({ pathname: '/event/match/[id]', params: { id: match.id } })} />
    </Screen>
  );
}
