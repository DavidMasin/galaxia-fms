// A practice match in one screen: who stands where, and on the field with it.

import { useState } from 'react';
import { View } from 'react-native';
import { FieldError, messageOf } from '@/api/client';
import type { ApiTeam } from '@/api/types';
import { Button, Field, Notice, Screen, Section, useAction } from '@/components/ui';
import { backToMatch } from '@/lib/back-to-match';
import { matchState } from '@/lib/clock';
import { loadPractice, repeated, teamNumber, teamsNow, UnknownTeams } from '@/lib/practice';
import { leftToRight } from '@/lib/scoring';
import { useAsk } from '@/store/dialog';
import { useClient, useLive, useMay, useOnline } from '@/store/session';
import { t } from '@/strings';
import { space } from '@/theme';

export default function PracticeMatch() {
  const client = useClient();
  const ask = useAsk();
  const game = useLive('game');
  const status = useLive('arenaStatus');
  const load = useLive('matchLoad');
  const time = useLive('matchTime');
  const { online } = useOnline();
  const mayAdd = useMay('settings');
  const { run, busy, error } = useAction();
  const [typed, setTyped] = useState<Record<string, string>>({});
  if (game === undefined || status === undefined) {
    return <Screen id="match.practice">{null}</Screen>;
  }
  const now = teamsNow(status, game.stations);
  const value = (station: string) => typed[station] ?? now[station];
  const teams = Object.fromEntries(game.stations.map((station) => [station, teamNumber(value(station))]));
  const twice = repeated(teams);
  const amount = Object.values(teams).filter((team) => team > 0).length;
  const state = matchState(time);
  const replaced = load !== undefined && load.Match.Id > 0 ? load.Match.LongName : null;

  const knownTeams = async () => (await client.get<{ teams: ApiTeam[] }>('/api/v1/teams')).teams.map((team) => team.id);
  // A mistyped number would become a team of the event, and a real match would go off the field, with one press.
  const press = () => run('load', async () => {
    const known = await knownTeams();
    const unknown = Object.values(teams).filter((team) => team > 0 && !known.includes(team));
    if (unknown.length > 0 ? !mayAdd : replaced === null) {
      await put(); // It says so itself when a team is missing, before it changes anything.
      return;
    }
    ask({
      title: replaced !== null ? t.practice.replaceAsk(replaced) : t.practice.addAsk(unknown.join(', ')),
      points: [
        ...(replaced !== null ? [t.practice.replaces(replaced)] : []),
        ...(unknown.length > 0 ? [t.practice.adds(unknown.join(', '))] : []),
      ],
      confirm: t.practice.load, onConfirm: put,
    });
  });
  const put = () => run('load', async () => {
    try {
      await loadPractice({
        match: (command, data, onMatch) => client.match(command, data, onMatch),
        addTeam: (id) => client.post('/api/v1/teams', { id }),
        knownTeams,
      }, game.stations, teams, mayAdd);
    } catch (failure) {
      throw failure instanceof UnknownTeams
        ? new FieldError(0, t.practice.unknown(failure.teams.join(', '))) : new Error(messageOf(failure));
    }
    backToMatch();
  });

  return (
    <Screen id="match.practice">
      {state !== 'pre' && (
        <Notice tone="warn" text={state === 'timeout' || state === 'after_timeout' ? t.practice.timeout : t.practice.notNow} testID="practice.notNow">
          <Button small title={t.practice.toMatch} onPress={backToMatch} style={{ alignSelf: 'flex-start' }} testID="practice.toMatch" />
        </Notice>
      )}
      {error !== null && <Notice text={error} testID="practice.error" />}
      <View style={{ flexDirection: 'row', gap: space.m }}>
        {leftToRight(game).map((alliance) => {
          const letter = game.alliances[0].id === alliance.id ? 'R' : 'B';
          return (
            <View key={alliance.id} style={{ flex: 1 }}>
              <Section title={alliance.name}>
                {game.stations.filter((station) => station.startsWith(letter)).map((station) => (
                  <Field
                    key={station} label={t.practice.station(alliance.name, station.slice(1))} value={value(station)}
                    keyboardType="number-pad" maxLength={5} placeholder="–" testID={`practice.${station}`} selectTextOnFocus
                    onChangeText={(text) => setTyped((before) => ({ ...before, [station]: text.replace(/\D/g, '') }))}
                  />
                ))}
              </Section>
            </View>
          );
        })}
      </View>
      {twice.length > 0 && <Notice tone="warn" text={t.practice.twice(twice.join(', '))} testID="practice.twice" />}
      <Section
        note={[
          t.practice.intro, amount === 0 ? t.practice.noTeams : t.practice.empty,
          replaced !== null ? t.practice.replaces(replaced) : '',
        ].filter(Boolean).join(' ')}
      >
        <Button
          title={t.practice.load} kind="primary" busy={busy !== null} testID="practice.load" onPress={press}
          disabled={!online || state !== 'pre' || twice.length > 0}
        />
        <Button
          title={t.practice.clear} disabled={amount === 0} testID="practice.clear"
          onPress={() => setTyped(Object.fromEntries(game.stations.map((station) => [station, ''])))}
        />
      </Section>
    </Screen>
  );
}
