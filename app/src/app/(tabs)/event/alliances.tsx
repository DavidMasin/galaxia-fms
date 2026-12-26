import { router } from 'expo-router';
import { Button, Empty, List, Row, Screen } from '@/components/ui';
import { useMay } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';

export default function Alliances() {
  const maySet = useMay('settings');
  const { data, error, loading, reload } = useRequest<{ alliances: { number: number; teams: number[] }[] }>(
    (client) => client.get('/api/v1/alliances'), 'alliances', 10000,
  );
  const web = (path: string, title: string) => () => router.push({ pathname: '/more/web', params: { path, title } });
  return (
    <Screen id="alliances" onRefresh={reload}>
      {data === undefined || data.alliances.length === 0
        ? <Empty text={t.event.noAlliances} loading={loading && data === undefined} error={data ? null : error} onRetry={reload} />
        : (
          <List>
            {data.alliances.map((alliance) => (
              <Row key={alliance.number} title={t.referee.alliance(alliance.number)} value={alliance.teams.join('  ')} valueTone="normal" />
            ))}
          </List>
        )}
      <Button title={t.event.bracket} icon="trophy" onPress={web('/displays/bracket', t.event.bracket)} testID="alliances.bracket" />
      {maySet && (
        <Button title={t.event.selection} icon="web" onPress={web('/alliance_selection', t.event.selection)} testID="alliances.selection" />
      )}
    </Screen>
  );
}
