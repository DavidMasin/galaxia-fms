// The films of the field's cameras by evening, and marking a moment while the robot is enabled. No film plays here: films
// stay on the computer that made them.

import { type Href, router, Stack } from 'expo-router';
import { useState } from 'react';
import { useWindowDimensions, View } from 'react-native';
import { haptics } from '@/components/haptics';
import { Button, Choices, Empty, List, Notice, Row, Screen, Section, Txt, useAction } from '@/components/ui';
import { lasted, loadRobot } from '@/lib/programming';
import { dogLogWord, evenings, type Film, filmTitle, loadFilms, marking, markMoment } from '@/lib/recordings';
import { useNow } from '@/lib/use-now';
import { sentence, timeOfDay } from '@/lib/words';
import { useClient, useMay } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { f } from '@/strings/recordings';
import { space } from '@/theme';

export default function Films() {
  const [only, setOnly] = useState<'all' | 'kept'>('all');
  const mayRobot = useMay('robot');
  const { data, error, loading, reload } = useRequest(loadFilms, 'films', 5000);
  const films = data?.films ?? [];
  // Older camera programs do not say what is kept.
  const knowsKept = films.some(({ kept }) => kept !== undefined);
  const shown = only === 'kept' && knowsKept ? films.filter(({ kept }) => kept) : films;
  const computers = data?.computers ?? [];
  const row = (film: Film) => {
    const doglog = dogLogWord(film);
    return (
      <Row
        key={`${film.computer} ${film.id}`} testID={`film.${film.id}`} title={filmTitle(film)} icon="film" iconTone={film.goingOn ? 'brand' : 'muted'}
        detail={[timeOfDay(film.started), film.goingOn ? f.goingOn : lasted(film.seconds), f.cameras(film.cameraNames.length), film.kept && f.kept].filter(Boolean).join(', ')}
        value={doglog?.short} valueTone={doglog?.tone}
        onPress={() => router.push({ pathname: '/more/recordings/[id]', params: { id: film.id, on: film.computer } } as unknown as Href)}
      />
    );
  };
  return (
    <Screen id="films" onRefresh={reload}>
      <Stack.Screen options={{ title: f.title }} />
      {mayRobot && <MarkNow filming={computers.some(({ live, recording }) => live && recording === true)} />}
      {knowsKept && (
        <Choices selected={only} onSelect={setOnly} testID="films.only" choices={[{ id: 'all', name: f.all }, { id: 'kept', name: f.kept }]} />
      )}
      {data !== undefined && error !== null && <Notice text={error} />}
      {computers.filter(({ live }) => !live).map((one) => (
        <Notice key={one.address} tone="warn" text={f.silent(one.computer ?? '')} testID="films.silent" />
      ))}
      {computers.filter(({ doglog }) => doglog?.problem).map((one) => (
        <Notice key={one.address} tone="warn" title={f.doglog.problem} text={sentence(one.doglog!.problem!)} testID="films.doglog.problem" />
      ))}
      {computers.filter(({ live, doglog }) => live && !doglog?.problem && (doglog?.waiting ?? 0) > 0).map((one) => (
        <Txt key={one.address} variant="small" tone="muted" testID="films.doglog.waiting">{f.doglog.waiting(one.doglog!.waiting!)}</Txt>
      ))}
      {shown.length === 0
        ? (
          <Empty
            text={data === null ? f.older : films.length > 0 ? f.noneKept : f.none} loading={loading && data === undefined} testID="films.none"
            error={data === undefined ? error : null} onRetry={reload}
          />
        )
        : evenings(shown).map((evening) => <Section key={evening.key} title={evening.title}><List>{evening.films.map(row)}</List></Section>)}
      {films.length > 0 && <Txt variant="tiny" tone="muted">{`${f.where((computers.length === 1 && computers[0].computer) || f.thatComputer, computers.some(({ doglog }) => doglog?.connected))} ${f.newest}`}</Txt>}
    </Screen>
  );
}

function MarkNow({ filming }: { filming: boolean }) {
  const client = useClient();
  const now = useNow();
  const { fontScale } = useWindowDimensions();
  const { run, busy, error } = useAction();
  const { data: robot, reload } = useRequest(loadRobot, 'films-robot', 1000);
  // Of which recording it was said: it is not about the next one.
  const [marked, setMarked] = useState<{ recording: string; words: string } | null>(null);
  if (robot === null) {
    return null; // An older Galaxia does not read the robot.
  }
  const { can, words } = marking(robot, filming, now);
  const current = robot?.recording?.goingOn ? robot.recording.id : null;
  const said = marked !== null && (current === null || current === marked.recording) ? `${marked.words} ` : '';
  return (
    <View style={{ gap: space.s }}>
      <Button
        title={f.mark.press} icon="flag" disabled={!can} busy={busy !== null} testID="films.mark" style={{ minHeight: 64 }}
        onPress={() => {
          const pressedAt = Date.now();
          return run('mark', async () => {
            setMarked(null);
            const { recording, at } = await markMoment(client, robot!, pressedAt);
            setMarked({ recording, words: f.mark.marked(lasted(at)) });
            haptics.good();
            await reload();
          });
        }}
      />
      {/* Always there and with room for its longest words, so that nothing below moves. */}
      <Txt variant="tiny" style={{ minHeight: 54 * fontScale }} tone={error !== null ? 'bad' : 'muted'} testID="films.marked">{error ?? `${said}${words}`}</Txt>
    </View>
  );
}
