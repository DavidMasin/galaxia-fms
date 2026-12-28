// How one robot's connection and battery went during a match, a test match too.

import { Stack, useLocalSearchParams } from 'expo-router';
import type { FieldClient } from '@/api/client';
import type { ApiMatch } from '@/api/types';
import { BatteryChart } from '@/components/robot-chart';
import { Empty, List, Notice, Row, Screen, Section } from '@/components/ui';
import { logsPath, outages, type RobotLog, type RobotLogs } from '@/lib/robot-log';
import { sentence } from '@/lib/words';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';

type Report = NonNullable<RobotLog['report']>;
interface Found { log?: RobotLog; report?: Report; risk: number }

const verdicts = { good: 'good', watch: 'warn', poor: 'bad' } as const;
const minute = 60000;

// Around the time a match began, as the clock of its log and that of the schedule can be some seconds apart.
async function logAt(client: FieldClient, start: string, station: string, team: string): Promise<Found> {
  const time = new Date(start).getTime();
  const answer = await client.get<RobotLogs>(logsPath({
    from: new Date(time - minute).toISOString(), to: new Date(time + minute).toISOString(),
  }), 15000);
  const own = (answer.logs ?? []).filter((log) => log.station === station && String(log.team) === team);
  const distance = (log: RobotLog) => Math.abs(new Date(log.start).getTime() - time);
  own.sort((a, b) => distance(a) - distance(b));
  return { log: own[0], report: own[0]?.report ?? undefined, risk: answer.brownoutRiskVolts };
}

async function find(client: FieldClient, params: { match?: string; station: string; team: string; start?: string }): Promise<Found> {
  const { match, station, team, start } = params;
  if (start !== undefined) {
    return logAt(client, start, station, team);
  }
  const { match: played } = await client.get<{ match: ApiMatch }>(`/api/v1/matches/${match}`);
  if (played.startedAt !== null) {
    const found = await logAt(client, played.startedAt, station, team);
    if (found.log !== undefined) {
      return found;
    }
  }
  // Without its samples there are still the numbers. A match can be played again; the last time counts.
  const { plays } = await client.get<{ plays: { report: Report | null }[] | null }>(`/api/v1/diagnostics/connection/${match}/${station}`);
  return { report: plays?.at(-1)?.report ?? undefined, risk: 0 };
}

export default function RobotScreen() {
  const params = useLocalSearchParams<{ match?: string; station: string; team: string; start?: string }>();
  const { data, error, loading, reload } = useRequest<Found>(
    (client) => find(client, params), `robot-${params.match}-${params.start}-${params.station}`,
  );
  const report = data?.report;
  const away = data?.log === undefined ? [] : outages(data.log);
  return (
    <Screen id="robotLog" onRefresh={reload}>
      <Stack.Screen options={{ title: params.team }} />
      {report === undefined
        ? <Empty text={t.logs.none} loading={loading && data === undefined} error={data ? null : error} onRetry={reload} />
        : (
          <>
            <Notice
              tone={verdicts[report.verdict as keyof typeof verdicts] ?? 'muted'} testID="robot.verdict"
              title={t.logs.verdicts[report.verdict as keyof typeof t.logs.verdicts] ?? report.verdict}
              text={(report.findings ?? []).map(sentence).join('\n') || t.logs.nothing}
            />
            {data?.log !== undefined && <BatteryChart log={data.log} risk={data.risk} />}
            <Section title={t.logs.numbers}>
              <List>
                <Row title={t.logs.lowestBattery} icon="battery" value={report.batteryVolts.min > 0 ? `${report.batteryVolts.min.toFixed(2)} V` : '–'} />
                <Row title={t.logs.away} icon="noWifi" value={`${report.robotDownSec.toFixed(1)} s`} />
                <Row title={t.station.lost} icon="radio" value={`${report.lostPackets} (${report.lossPercent.toFixed(1)}%)`} />
                <Row title={t.logs.slowest} icon="timer" value={`${Math.round(report.tripTimeMs.max)} ms`} />
              </List>
            </Section>
            {away.length > 0 && (
              <Section title={t.robotLog.outages}>
                <List>
                  {away.slice(0, 20).map(({ from, to }) => (
                    <Row key={from} title={t.robotLog.outage(from.toFixed(0), to.toFixed(0))} value={`${(to - from).toFixed(1)} s`} />
                  ))}
                </List>
              </Section>
            )}
          </>
        )}
    </Screen>
  );
}
