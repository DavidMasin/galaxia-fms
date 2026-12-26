import { Choices, Notice, Screen, Section, useAction } from '@/components/ui';
import { useClient, useLive } from '@/store/session';
import { t } from '@/strings';

type Audience = keyof typeof t.displays.audienceModes;
type Stations = keyof typeof t.displays.stationModes;

const choicesOf = <T extends string>(modes: Record<T, string>) => (
  Object.entries(modes) as [T, string][]).map(([id, name]) => ({ id, name }));

export default function Displays() {
  const client = useClient();
  const audience = useLive('audienceDisplayMode');
  const stations = useLive('allianceStationDisplayMode');
  const { run, error } = useAction();
  return (
    <Screen id="match.displays">
      {error !== null && <Notice text={error} />}
      <Section title={t.displays.audience} note={t.displays.audienceNote}>
        <Choices<Audience>
          testID="displays.audience" choices={choicesOf(t.displays.audienceModes)} selected={audience as Audience}
          onSelect={(mode) => run('audience', () => client.match('audience_display', mode))}
        />
      </Section>
      <Section title={t.displays.stations} note={t.displays.stationsNote}>
        <Choices<Stations>
          testID="displays.stations" choices={choicesOf(t.displays.stationModes)} selected={stations as Stations}
          onSelect={(mode) => run('stations', () => client.match('station_display', mode))}
        />
      </Section>
    </Screen>
  );
}
