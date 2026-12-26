import { router } from 'expo-router';
import { Pressable, View } from 'react-native';
import { Empty, Figure, List, Notice, Screen, Txt, useWide } from '@/components/ui';
import { useSession } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';
import { space, useColors } from '@/theme';

interface Rankings {
  columns: { name: string; decimals: number }[];
  rankings: { rank: number; team: number; played: number; wins: number; losses: number; ties: number; values: number[] }[];
}

export default function RankingsScreen() {
  const colors = useColors();
  const wide = useWide();
  const { account } = useSession();
  const { data, error, loading, reload } = useRequest<Rankings>((client) => client.get('/api/v1/rankings'), 'rankings', 15000);
  if (data === undefined || data.rankings.length === 0) {
    return (
      <Screen id="rankings" onRefresh={reload}>
        <Empty text={t.event.noRankings} loading={loading && data === undefined} error={data ? null : error} onRetry={reload} />
      </Screen>
    );
  }
  const columns = data.columns.slice(0, wide ? 5 : 2);
  return (
    <Screen id="rankings" onRefresh={reload} wide>
      {error !== null && <Notice text={error} />}
      <View style={{ flexDirection: 'row', paddingHorizontal: space.l, gap: space.s }}>
        <Txt variant="tiny" tone="muted" style={{ width: 36 }}>#</Txt>
        <Txt variant="tiny" tone="muted" style={{ flex: 1 }}>{t.event.team}</Txt>
        {columns.map((column) => (
          <Txt key={column.name} variant="tiny" tone="muted" style={{ width: 72, textAlign: 'right' }}>{column.name}</Txt>
        ))}
      </View>
      <List>
        {data.rankings.map((row) => (
          <Pressable
            key={row.team} testID={`rank.${row.team}`} accessibilityRole="button"
            onPress={() => router.push({ pathname: '/event/team/[id]', params: { id: row.team } })}
            style={{
              flexDirection: 'row', alignItems: 'center', gap: space.s, minHeight: 56, paddingVertical: space.s,
              paddingHorizontal: space.l,
              ...(row.team === account?.team && { backgroundColor: colors.brandSoft }),
            }}
          >
            <Figure size={18} style={{ width: 36 }} color={colors.muted}>{row.rank}</Figure>
            <View style={{ flex: 1 }}>
              <Figure size={20}>{row.team}</Figure>
              <Txt variant="tiny" tone="muted">{t.event.record(row.wins, row.losses, row.ties)}</Txt>
            </View>
            {columns.map((column, index) => (
              <Figure key={column.name} size={17} style={{ width: 72, textAlign: 'right' }}>
                {(row.values[index] ?? 0).toFixed(column.decimals)}
              </Figure>
            ))}
          </Pressable>
        ))}
      </List>
    </Screen>
  );
}
