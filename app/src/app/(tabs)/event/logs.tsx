import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { MatchList } from '@/components/match-list';
import { Button, Choices, Empty, Field, List, Row, Screen, Section } from '@/components/ui';
import { joined, type LogDay, logsPath, type RobotLog, type RobotLogs, stretches } from '@/lib/robot-log';
import { timeOfDay } from '@/lib/words';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';

const tones = { good: 'good', watch: 'warn', poor: 'bad' } as const;

// Of a whole day only what the list shows is kept: the samples of one robot are loaded again when somebody opens it.
type Listed = Omit<RobotLog, 'samples'>;

export default function Logs() {
  const params = useLocalSearchParams<{ team?: string }>();
  const [team, setTeam] = useState(params.team ?? '');
  const [day, setDay] = useState<LogDay>('now');
  const { data, error, loading, reload } = useRequest<Listed[]>(async (client) => {
    const parts: RobotLogs[] = [];
    for (const stretch of stretches(day)) {
      const part = await client.get<RobotLogs>(logsPath(stretch), 20000);
      parts.push({ ...part, logs: (part.logs ?? []).map((log) => ({ ...log, samples: undefined as never })) });
    }
    return joined(parts);
  }, `robot-logs-${day}`);
  const logs = (data ?? []).filter((log) => team === '' || String(log.team) === team);
  const number = Number(team);
  return (
    <Screen id="logs" onRefresh={reload}>
      <Section>
        <Field label={t.robotLog.teamOnly} value={team} onChangeText={(text) => setTeam(text.replace(/\D/g, ''))} keyboardType="number-pad" testID="logs.team" />
        {number > 0 && (
          <Button
            title={t.robotLog.older} icon="web" testID="logs.open"
            onPress={() => router.push({ pathname: '/more/web', params: { path: `/match_logs/team/${number}` } })}
          />
        )}
      </Section>
      <Section title={t.robotLog.recent}>
        <Choices
          selected={day} onSelect={setDay} testID="logs.day"
          choices={(['now', 'today', 'yesterday'] as const).map((id) => ({ id, name: t.robotLog.days[id] }))}
        />
        {logs.length === 0
          ? <Empty text={t.robotLog.none} loading={loading && data === undefined} error={data ? null : error} onRetry={reload} testID="logs.none" />
          : (
            <List>
              {logs.map((log) => (
                <Row
                  key={`${log.start}.${log.station}`} testID={`log.${log.station}.${log.team}`} title={String(log.team)}
                  detail={`${log.match}, ${timeOfDay(log.start)}, ${log.station}`}
                  value={t.robotLog.short[log.report?.verdict as keyof typeof t.robotLog.short] ?? ''}
                  valueTone={tones[log.report?.verdict as keyof typeof tones] ?? 'muted'}
                  onPress={() => router.push({
                    pathname: '/event/robot', params: { start: log.start, station: log.station, team: log.team },
                  })}
                />
              ))}
            </List>
          )}
      </Section>
      <Section title={t.robotLog.byMatch}>
        <MatchList onChoose={(match) => router.push({ pathname: '/event/match/[id]', params: { id: match.id } })} />
      </Section>
    </Screen>
  );
}
