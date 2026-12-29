// Runs one match of any kind. Starting has to be held; what cannot be taken back is asked about with the match's name.

import { router, useLocalSearchParams } from 'expo-router';
import { View } from 'react-native';
import { ClockPanel, StationLine } from './match';
import { Button, HoldButton, List, Notice, Row, Screen, Section, useAction } from './ui';
import { matchState } from '@/lib/clock';
import { panelsOf } from '@/lib/scoring';
import { sentence } from '@/lib/words';
import { useAsk } from '@/store/dialog';
import { useClient, useLive, useMay, useOnline } from '@/store/session';
import { t } from '@/strings';
import { space } from '@/theme';

export function MatchControl() {
  const { top } = useLocalSearchParams<{ top?: string }>();
  const client = useClient();
  const ask = useAsk();
  const { online } = useOnline();
  const game = useLive('game');
  const time = useLive('matchTime');
  const load = useLive('matchLoad');
  const status = useLive('arenaStatus');
  const scoring = useLive('scoringStatus');
  const practice = useLive('practice');
  const mayRun = useMay('run_matches');
  const mayDisplays = useMay('displays');
  const { run, busy, error } = useAction();

  const state = matchState(time);
  const match = load?.Match;
  const name = match?.LongName ?? '';
  const missing = status?.StartMatchConditions ?? [];
  const command = (what: string, data?: unknown) => run(what, () => client.match(what, data, match?.Id));

  const waiting = game === undefined || scoring === undefined ? [] : panelsOf(game).flatMap((panel) => {
    const panelStatus = scoring.PositionStatuses[panel.id];
    return !panelStatus || panelStatus.Ready || panelStatus.NumPanels === 0 ? []
      : [t.match.waiting(panel.name, panelStatus.NumPanelsReady, panelStatus.NumPanels)];
  });

  return (
    <Screen id="match" top={top}>
      <ClockPanel />
      {error !== null && <Notice text={error} testID="match.error" />}
      {!mayRun && <Notice tone="muted" text={t.match.viewOnly} />}

      {mayRun && state === 'pre' && (
        <Section>
          {missing.length > 0 && (
            <Notice tone="warn" title={t.home.notReady} text={missing.map(sentence).join('\n')} testID="match.notReady" />
          )}
          <HoldButton
            title={t.match.start(name)} holdTitle={t.match.startHold} testID="match.start" busy={busy === 'start'}
            disabled={!online || !status?.CanStartMatch} onDone={() => command('start', { MuteMatchSounds: false })}
          />
        </Section>
      )}
      {mayRun && (state === 'running' || state === 'countdown') && (
        <Notice tone="muted" text={t.match.stopBelow} />
      )}
      {mayRun && (state === 'timeout' || state === 'after_timeout') && (
        <Button
          title={t.match.endTimeout} busy={busy === 'abort'} testID="match.endTimeout"
          onPress={() => ask({
            title: t.match.endTimeoutAsk, confirm: t.match.endTimeout, onConfirm: () => command('abort'),
          })}
        />
      )}
      {mayRun && state === 'post' && (
        <Section title={t.match.after}>
          {waiting.length > 0 && <Notice tone="warn" title={t.match.waitingTitle} text={waiting.join('\n')} />}
          <Button
            title={t.match.commit} kind="primary" busy={busy === 'commit'} testID="match.commit"
            onPress={() => ask({
              title: t.match.commitAsk(name), text: t.match.commitText, points: waiting, confirm: t.match.commit,
              onConfirm: () => command('commit'),
            })}
          />
          <View style={{ flexDirection: 'row', gap: space.m }}>
            <Button
              title={t.match.signalVolunteers} style={{ flex: 1 }} busy={busy === 'signal_volunteers'}
              testID="match.signalVolunteers" onPress={() => command('signal_volunteers')}
            />
            <Button
              title={t.match.signalReset} style={{ flex: 1 }} busy={busy === 'signal_reset'} testID="match.signalReset"
              onPress={() => command('signal_reset')}
            />
          </View>
          <Button
            title={t.match.discard} kind="danger" busy={busy === 'discard'} testID="match.discard"
            onPress={() => ask({
              title: t.match.discardAsk(name), text: t.match.discardText, confirm: t.match.discard, danger: true,
              hold: t.hold, onConfirm: () => command('discard'),
            })}
          />
        </Section>
      )}

      <Section title={t.home.stations}>
        <List>
          {(game?.stations ?? []).map((id) => <StationLine key={id} id={id} />)}
        </List>
      </Section>

      <List>
        {practice !== undefined && (
          <Row title={t.drive.home} icon="play" iconTone="brand" testID="match.drive" onPress={() => router.push('/match/drive')} />
        )}
        {mayRun && (
          <Row
            title={t.titles.match.practice} icon="play" iconTone="brand" detail={t.practice.detail} testID="match.practice"
            onPress={() => router.push('/match/practice')}
          />
        )}
        {mayRun && (
          <Row title={t.titles.match.load} icon="list" testID="match.load" onPress={() => router.push('/match/load')} />
        )}
        {mayRun && (
          <Row
            title={t.titles.match.teams} icon="swap" testID="match.teams" detail={t.match.teamsDetail}
            onPress={() => router.push('/match/teams')}
          />
        )}
        {mayRun && (
          <Row title={t.titles.match.timeout} icon="timer" testID="match.timeout" onPress={() => router.push('/match/timeout')} />
        )}
        {mayDisplays && (
          <Row title={t.titles.match.displays} icon="display" testID="match.displays" onPress={() => router.push('/match/displays')} />
        )}
        <Row title={t.titles.event.logs} icon="log" testID="match.logs" onPress={() => router.push('/event/logs')} />
      </List>
    </Screen>
  );
}
