// The robot's values, found by a part of their names, and those that were picked as charts. For now and for a recording.

import { useState } from 'react';
import { View } from 'react-native';
import type { RobotSeries, RobotValue } from '@/api/types';
import { ValueChart } from '@/components/value-chart';
import { Empty, Field, List, Notice, Row, Section } from '@/components/ui';
import type { FieldClient } from '@/api/client';
import { canChart, found, seriesQuery, splitName, valueText } from '@/lib/programming';
import { count } from '@/lib/words';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';
import { space } from '@/theme';

const most = 4; // Charts on one screen of a phone.
const listed = 60;

// second are the same values of the recording this one is compared with, and marks the moments somebody marked.
export interface Charts {
  series: RobotSeries[]; from: number; to: number; end: number; second?: { series: RobotSeries[]; end: number }; marks?: number[];
}

export function RobotValues({ path, id, everyMs, loadCharts, chartQuery }: {
  // Where the values are, and the same for the series of some of them.
  path: string; id: string; everyMs: number;
  loadCharts: (client: FieldClient, query: string) => Promise<Charts>;
  chartQuery: Record<string, number>;
}) {
  const [search, setSearch] = useState('');
  const [picked, setPicked] = useState<string[]>([]);
  const { data, error, loading, reload } = useRequest<{ total: number; values: RobotValue[] }>(
    async (client) => found(await client.get(`${path}?limit=${listed}&search=${encodeURIComponent(search.trim())}`), search, listed),
    `${id}-values-${search.trim()}`, everyMs,
  );
  const charts = useRequest<Charts | null>(
    async (client) => (picked.length === 0 ? null : loadCharts(client, seriesQuery(picked, chartQuery))), `${id}-charts-${picked.join(' ')}`, everyMs,
  );
  const values = data?.values ?? [];
  const pick = (name: string) => setPicked((now) => (now.includes(name) ? now.filter((one) => one !== name) : [...now, name].slice(-most)));
  return (
    <>
      {picked.length > 0 && (
        <View style={{ gap: space.m }} testID="values.charts">
          {charts.error !== null && <Notice text={charts.error} />}
          {charts.data?.series.map((series) => {
            const { from, to, end, second, marks } = charts.data!;
            const other = second?.series.find(({ name }) => name === series.name);
            return (
              <ValueChart
                key={series.name} series={series} from={from} to={to} end={end} marks={marks} testID={`values.chart.${series.name}`}
                second={other && { series: other, end: second!.end }}
              />
            );
          })}
        </View>
      )}
      <Field
        label={t.programming.find} hint={t.programming.findHint} value={search} onChangeText={setSearch} testID="values.search"
        autoCapitalize="none" autoCorrect={false} spellCheck={false}
      />
      {data !== undefined && error !== null && <Notice text={error} />}
      {values.length === 0
        ? <Empty text={t.programming.noValues} loading={loading && data === undefined} error={data ? null : error} onRetry={reload} testID="values.none" />
        : (
          <Section title={count(data!.total, t.programming.value)} note={data!.total > values.length ? t.programming.more(values.length) : t.programming.pickNote(most)}>
            <List>
              {values.map((value) => {
                const { last, folder } = splitName(value.name);
                const on = picked.includes(value.name);
                return (
                  <Row
                    key={value.name} title={last} detail={folder} value={valueText({ value: value.value ?? value.last, unit: value.unit })} valueTone="normal" testID={`values.${value.name}`}
                    icon={canChart(value) ? (on ? 'check' : 'chart') : undefined} iconTone={on ? 'brand' : 'muted'} chevron={false}
                    onPress={canChart(value) ? () => pick(value.name) : undefined}
                  />
                );
              })}
            </List>
          </Section>
        )}
    </>
  );
}
