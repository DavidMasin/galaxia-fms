// The field at a glance: is it ready, and if not, what is missing.

import { router, Stack } from 'expo-router';
import { useEffect, useState } from 'react';
import { Pressable } from 'react-native';
import type { DeviceList, FieldAppState } from '@/api/types';
import { Mark } from '@/components/mark';
import { ClockPanel, stationLabel, StationLine } from '@/components/match';
import { Motion } from '@/components/motion';
import { Button, List, Notice, Row, Screen, Section, useAction, useWide } from '@/components/ui';
import { matchState } from '@/lib/clock';
import { withoutEvent } from '@/lib/field-use';
import { practiceComesFirst } from '@/lib/practice-runs';
import { count, sentence } from '@/lib/words';
import { useFieldUse } from '@/store/field-use';
import { useClient, useLive, useMay, useOnline, useSession } from '@/store/session';
import { readFlag, setFlag } from '@/store/storage';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';

interface Cameras { total: number; live: number; recording: boolean; problems: unknown[] }

export default function FieldScreen() {
  const { field, open } = useSession();
  const wide = useWide();
  const { everOnline } = useOnline();
  const client = useClient();
  const game = useLive('game');
  const time = useLive('matchTime');
  const status = useLive('arenaStatus');
  const practice = useLive('practice');
  const use = useFieldUse();
  const faults = useLive('deviceFaults') ?? [];
  const mayDevices = useMay('devices');
  const mayStop = useMay('stop');
  const { run, error, busy } = useAction();
  const cameras = useRequest<Cameras>((c) => c.get('/api/v1/cameras'), 'cameras', 10000);
  const fieldApp = useRequest<FieldAppState>((c) => c.get('/api/v1/field-app/state'), 'field-app', 15000);
  const devices = useRequest<DeviceList>((c) => c.get('/api/v1/devices'), 'device-list', 5000);
  const [stopRead, setStopRead] = useState(true);
  useEffect(() => {
    readFlag('stop-read').then(setStopRead);
  }, []);

  const state = matchState(time);
  const missing = status?.StartMatchConditions ?? [];
  const before = state === 'pre';
  const allBypassed = Object.values(status?.AllianceStations ?? {}).every((station) => station.Bypass);
  const mode = fieldApp.data?.modes.find((candidate) => candidate.id === fieldApp.data?.mode);

  return (
    <Screen id="home">
      <Stack.Screen options={{ title: field?.name ?? t.tabs.field, headerLeft: wide ? undefined : () => <Mark size={32} /> }} />
      {mayStop && !stopRead && (
        <Notice tone="warn" title={t.home.stopTitle} text={t.home.stopText} testID="home.stopNote">
          <Button
            small title={t.home.understood} testID="home.stopNote.ok"
            onPress={() => {
              setStopRead(true);
              setFlag('stop-read');
            }}
          />
        </Notice>
      )}
      <ClockPanel />
      {practiceComesFirst(practice, use) && (
        <List>
          <Row
            title={t.drive.home} icon="play" iconTone="brand" testID="home.practice"
            detail={[practice!.driver, t.drive.states[practice!.state]].filter(Boolean).join(', ')} onPress={() => router.navigate('/match')}
          />
        </List>
      )}
      {/* Without a PLC the FMS reports this stop as pressed, and it means nothing. */}
      {status?.PlcIsHealthy && status.FieldEStop && <Notice title={t.home.fieldStop} text={t.home.fieldStopText} testID="home.fieldStop" />}
      {status?.DriverStationsInControl && <Notice tone="warn" text={t.home.driverStations} />}
      {everOnline && before && (
        status?.CanStartMatch
          ? <Notice tone={allBypassed ? 'warn' : 'good'} text={allBypassed ? t.home.readyBypassed : t.home.ready} testID="home.ready" />
          : missing.length > 0 && (
            <Notice tone="warn" title={t.home.notReady} text={missing.map(sentence).join('\n')} testID="home.notReady" />
          )
      )}
      {devices.data?.motion.lock && <Motion motion={devices.data.motion} onChange={devices.reload} />}
      <Section title={t.home.stations} note={t.home.stationsNote}>
        <List testID="home.stations">
          {(game?.stations ?? []).map((id) => (
            <Pressable
              key={id} testID={`station.${id}`} accessibilityRole="button" accessibilityLabel={stationLabel(status, game, id)}
              onPress={() => router.push({ pathname: '/field/[station]', params: { station: id } })}
            >
              <StationLine id={id} />
            </Pressable>
          ))}
        </List>
      </Section>
      {faults.length > 0 && (
        <Section
          title={t.home.faults}
          action={mayDevices && (
            <Button
              small title={t.home.clearFaults} busy={busy !== null} testID="home.clearFaults"
              onPress={() => run('faults', () => client.match('clear_faults'))}
            />
          )}
        >
          {error !== null && <Notice text={error} />}
          <List>
            {faults.map((fault) => (
              <Row
                key={`${fault.device}/${fault.binding}`} icon="warning" iconTone="bad" title={fault.device}
                detail={sentence(fault.reason)}
                onPress={mayDevices ? () => router.push({ pathname: '/more/device/[id]', params: { id: fault.device } }) : undefined}
              />
            ))}
          </List>
        </Section>
      )}
      <Section title={t.home.around}>
        <List>
          <Row
            title={t.titles.more.cameras} icon="camera" testID="home.cameras"
            value={cameras.data === undefined ? '' : cameras.data.total === 0 ? t.cameras.none
              : cameras.data.recording ? t.cameras.recording : t.cameras.live(cameras.data.live, cameras.data.total)}
            valueTone={cameras.data !== undefined && cameras.data.live < cameras.data.total ? 'warn' : 'muted'}
            onPress={() => router.push('/more/cameras')}
          />
          <Row
            title={t.titles.more.mode} icon="mode" testID="home.mode"
            value={mode?.title ?? (fieldApp.error !== null ? t.mode.unknown : '')} onPress={() => router.push('/more/mode')}
          />
          <Row
            title={t.titles.more.devices} icon="devices" testID="home.devices"
            value={faults.length > 0 ? count(faults.length, t.home.fault, t.home.faultsWord) : ''} valueTone="bad"
            onPress={() => router.push('/more/devices')}
          />
          {withoutEvent(use) && (
            <Row title={t.drive.tournament} detail={t.drive.tournamentDetail} icon="trophy" testID="home.tournament" onPress={() => router.push('/event')} />
          )}
        </List>
      </Section>
      {open && <Notice tone="muted" text={t.home.open} />}
    </Screen>
  );
}
