import { router } from 'expo-router';
import { useState } from 'react';
import { Button, Field, Notice, Screen, Section, useAction } from '@/components/ui';
import { useClient, useLive } from '@/store/session';
import { t } from '@/strings';

export default function MatchTeams() {
  const client = useClient();
  const game = useLive('game');
  const load = useLive('matchLoad');
  const { run, busy, error } = useAction();
  const [typed, setTyped] = useState<Record<string, string>>({});
  if (game === undefined || load === undefined) {
    return <Screen id="match.teams">{null}</Screen>;
  }
  const value = (station: string) => typed[station] ?? String(load.Teams[station]?.Id ?? '');
  const save = async () => {
    const number = (station: string) => Number(value(station)) || 0;
    const teams = {
      Red1: number('R1'), Red2: number('R2'), Red3: number('R3'),
      Blue1: number('B1'), Blue2: number('B2'), Blue3: number('B3'),
    };
    if (await run('teams', () => client.match('teams', teams, load.Match.Id))) {
      router.back();
    }
  };
  return (
    <Screen id="match.teams">
      {!load.AllowSubstitution && <Notice tone="warn" text={t.match.noSubstitution} />}
      {game.alliances.map((alliance, index) => (
        <Section key={alliance.id} title={alliance.name}>
          {game.stations.filter((station) => station.startsWith(index === 0 ? 'R' : 'B')).map((station) => (
            <Field
              key={station} label={t.stop.position(alliance.name, station.slice(1))} testID={`teams.${station}`}
              value={value(station)} keyboardType="number-pad" editable={load.AllowSubstitution}
              onChangeText={(text) => setTyped({ ...typed, [station]: text.replace(/\D/g, '') })}
            />
          ))}
        </Section>
      ))}
      {error !== null && <Notice text={error} testID="teams.error" />}
      <Button
        title={t.save} kind="primary" busy={busy !== null} onPress={save} testID="teams.save"
        disabled={!load.AllowSubstitution || Object.keys(typed).length === 0}
      />
    </Screen>
  );
}
