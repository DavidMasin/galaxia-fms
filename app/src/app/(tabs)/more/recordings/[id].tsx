// One film: what is known of it, what the robot said meanwhile, and the way to it in DogLog Studio.

import { router, Stack, useLocalSearchParams } from 'expo-router';
import { Linking } from 'react-native';
import { Button, Empty, List, Notice, Row, Screen, Section, Txt, useAction } from '@/components/ui';
import { moment } from '@/lib/access';
import { lasted } from '@/lib/programming';
import { dogLogWord, filmTitle, loadFilms, studioLink } from '@/lib/recordings';
import { sentence } from '@/lib/words';
import { useMay } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { f } from '@/strings/recordings';

export default function FilmScreen() {
  const { id, on } = useLocalSearchParams<{ id: string; on?: string }>();
  const mayRobot = useMay('robot');
  const { run, busy, error: openError } = useAction();
  const { data, error, loading, reload } = useRequest(loadFilms, 'film', 5000);
  const film = data?.films.find((one) => one.id === id && (on === undefined || one.computer === on));
  if (film === undefined) {
    return (
      <Screen id="film" onRefresh={reload}>
        <Stack.Screen options={{ title: f.one }} />
        <Empty text={f.gone} loading={loading && data === undefined} error={data === undefined ? error : null} onRetry={reload} testID="film.gone" />
      </Screen>
    );
  }
  const doglog = dogLogWord(film);
  const link = studioLink(film);
  const robots = film.robots ?? [];
  return (
    <Screen id="film" onRefresh={reload}>
      <Stack.Screen options={{ title: filmTitle(film) }} />
      {error !== null && <Notice text={error} />}
      {!film.live && <Notice tone="warn" text={f.silent(film.computer)} />}
      <List>
        <Row title={f.started} value={moment(film.started)} />
        <Row title={f.length} value={film.goingOn ? f.goingOn : lasted(film.seconds)} />
        <Row title={f.from} value={film.cameraNames.join(', ') || f.cameras(0)} testID="film.cameras" />
        {film.computer !== '' && <Row title={f.computer} value={film.computer} />}
        {film.kept && <Row title={f.keep} detail={f.keepNote} icon="check" testID="film.kept" />}
      </List>
      {mayRobot && robots.length > 0 && (
        <List>
          {robots.map((robot, index) => (
            <Row
              key={robot} title={robots.length === 1 ? f.robot : f.robotNumber(index + 1)} detail={f.robotDetail} icon="chart" testID={`film.robot.${robot}`}
              onPress={() => router.push({ pathname: '/more/programming/recording/[id]', params: { id: robot } })}
            />
          ))}
        </List>
      )}
      {doglog !== null && (
        <Section title={f.doglog.title}>
          <List>
            <Row title={doglog.text} detail={film.doglog?.problem ? sentence(film.doglog.problem) : ''} icon={doglog.tone === 'good' ? 'check' : doglog.tone === 'warn' ? 'warning' : 'circle'} iconTone={doglog.tone} testID="film.doglog" />
            {film.doglog?.run ? <Row title={f.doglog.run} detail={film.doglog.run} testID="film.doglog.run" /> : null}
          </List>
          {link !== null && (
            <Button
              title={f.doglog.open} icon="web" busy={busy === 'open'} testID="film.doglog.open"
              onPress={() => run('open', () => Linking.openURL(link).catch(() => { throw new Error(f.doglog.cannotOpen); }))}
            />
          )}
          {film.doglog?.state === 'registered' && <Txt variant="tiny" tone="muted">{link !== null ? f.doglog.openNote : f.doglog.noLink}</Txt>}
          {openError !== null && <Notice text={openError} testID="film.doglog.error" />}
        </Section>
      )}
      <Txt variant="tiny" tone="muted">{f.where(film.computer || f.thatComputer, doglog !== null)}</Txt>
    </Screen>
  );
}
