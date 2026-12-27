// How one robot's connection went during a match.

import { Stack, useLocalSearchParams } from 'expo-router';
import { Empty, List, Notice, Row, Screen, Section } from '@/components/ui';
import { sentence } from '@/lib/words';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';

interface Stats { min: number; max: number }
interface Report {
  samples: number; lostPackets: number; lossPercent: number; robotDownSec: number; verdict: string; findings: string[] | null;
  tripTimeMs: Stats; batteryVolts: Stats; outages: unknown[] | null;
}

const verdicts = { good: 'good', watch: 'warn', poor: 'bad' } as const;

export default function RobotLog() {
  const { match, station, team } = useLocalSearchParams<{ match: string; station: string; team: string }>();
  const { data, error, loading, reload } = useRequest<{ plays: { report: Report | null }[] | null }>(
    (client) => client.get(`/api/v1/diagnostics/connection/${match}/${station}`), `robot-${match}-${station}`,
  );
  const report = data?.plays?.at(-1)?.report ?? undefined; // A match can be played again; the last time counts.
  return (
    <Screen id="robotLog" onRefresh={reload}>
      <Stack.Screen options={{ title: team }} />
      {report === undefined
        ? <Empty text={t.logs.none} loading={loading && data === undefined} error={data ? null : error} onRetry={reload} />
        : (
          <>
            <Notice
              tone={verdicts[report.verdict as keyof typeof verdicts] ?? 'muted'}
              title={t.logs.verdicts[report.verdict as keyof typeof t.logs.verdicts] ?? report.verdict}
              text={(report.findings ?? []).map(sentence).join('\n') || t.logs.nothing}
            />
            <Section title={t.logs.numbers}>
              <List>
                <Row title={t.logs.lowestBattery} icon="battery" value={`${report.batteryVolts.min.toFixed(2)} V`} />
                <Row title={t.logs.away} icon="noWifi" value={`${report.robotDownSec.toFixed(1)} s`} />
                <Row title={t.station.lost} icon="radio" value={`${report.lostPackets} (${report.lossPercent.toFixed(1)}%)`} />
                <Row title={t.logs.slowest} icon="timer" value={`${Math.round(report.tripTimeMs.max)} ms`} />
              </List>
            </Section>
          </>
        )}
    </Screen>
  );
}
