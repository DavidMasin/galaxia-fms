// Which robots drive in the practice, and from which stations.

import { router } from 'expo-router';
import { useState } from 'react';
import { View } from 'react-native';
import { Button, Empty, Field, Notice, Screen, Section, useAction } from '@/components/ui';
import { isUnderWay } from '@/lib/practice-runs';
import { repeated, teamNumber } from '@/lib/practice';
import { leftToRight } from '@/lib/scoring';
import { useClient, useLive, useOnline } from '@/store/session';
import { t } from '@/strings';
import { space } from '@/theme';

export default function Robots() {
  const client = useClient();
  const { online } = useOnline();
  const game = useLive('game');
  const practice = useLive('practice');
  const { run, busy, error } = useAction();
  const [typed, setTyped] = useState<Record<string, string>>({});
  if (game === undefined || practice === undefined) {
    return <Screen id="robots"><Empty text={t.drive.older} /></Screen>;
  }
  const value = (station: string) => typed[station] ?? String(practice.teams?.[station] || '');
  const teams = Object.fromEntries(game.stations.map((station) => [station, teamNumber(value(station))]));
  const twice = repeated(teams);
  const none = Object.values(teams).every((team) => team === 0);
  const save = async () => {
    if (await run('save', () => client.post('/api/v1/practice/setup', { teams }))) {
      router.back();
    }
  };
  return (
    <Screen id="robots">
      <View style={{ flexDirection: 'row', gap: space.m }}>
        {leftToRight(game).map((alliance) => {
          const letter = game.alliances[0].id === alliance.id ? 'R' : 'B';
          return (
            <View key={alliance.id} style={{ flex: 1 }}>
              <Section title={alliance.name}>
                {game.stations.filter((station) => station.startsWith(letter)).map((station) => (
                  <Field
                    key={station} label={t.practice.station(alliance.name, station.slice(1))} value={value(station)}
                    keyboardType="number-pad" maxLength={5} placeholder="–" testID={`robots.${station}`} selectTextOnFocus
                    onChangeText={(text) => setTyped((before) => ({ ...before, [station]: text.replace(/\D/g, '') }))}
                  />
                ))}
              </Section>
            </View>
          );
        })}
      </View>
      <Section note={t.drive.robotsNote}>
        <Button
          title={t.save} kind="primary" busy={busy !== null} testID="robots.save" onPress={save}
          disabled={!online || none || twice.length > 0 || isUnderWay(practice)}
        />
        {twice.length > 0 && <Notice tone="warn" text={t.practice.twice(twice.join(', '))} testID="robots.twice" />}
        {error !== null && <Notice text={error} testID="robots.error" />}
      </Section>
    </Screen>
  );
}
