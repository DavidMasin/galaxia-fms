// One value over time. The line is broken where the robot said nothing.

import { useState } from 'react';
import { StyleSheet, View } from 'react-native';
import Svg, { Line, Path } from 'react-native-svg';
import type { RobotSeries } from '@/api/types';
import { heldLine, splitName } from '@/lib/programming';
import { t } from '@/strings';
import { r } from '@/strings/app-robot';
import { space, useColors } from '@/theme';
import { Panel, Txt } from './ui';

const height = 110;
const inset = 6;

const short = (value: number) => String(Math.round(value * 100) / 100);

export interface SecondSeries { series: RobotSeries; end: number }

const numbers = (series: RobotSeries) => (series.values ?? []).map((value) => (typeof value === 'boolean' ? Number(value) : value));

function rangeOf(values: (number | null)[]): { lowest: number; highest: number } | null {
  const known = values.filter((value): value is number => value !== null && Number.isFinite(value));
  return known.length === 0 ? null : { lowest: known.reduce((a, b) => Math.min(a, b)), highest: known.reduce((a, b) => Math.max(a, b)) };
}

// from and to are the stretch of time that is shown, so that charts under one another have the same one. The last value
// holds until end, which is when the robot was last heard. second is the same value of another recording, and marks
// are moments. The chart reaches at least from floor to ceiling, so that a small change does not look like a big one.
export function ValueChart({ series, from, to, end, second, marks = [], title, floor, ceiling, testID }: {
  series: RobotSeries; from: number; to: number; end: number; second?: SecondSeries; marks?: number[]; title?: string;
  floor?: number; ceiling?: number; testID?: string;
}) {
  const colors = useColors();
  const [width, setWidth] = useState(0);
  const mine = rangeOf(numbers(series));
  const others = second === undefined ? null : rangeOf(numbers(second.series));
  const { last, folder } = title === undefined ? splitName(series.name) : { last: title, folder: '' };
  const both = [mine, others].filter((range) => range !== null);
  const lowest = Math.min(...both.map((range) => range.lowest), floor ?? Infinity);
  const highest = Math.max(...both.map((range) => range.highest), ceiling ?? -Infinity);
  const x = (seconds: number) => ((seconds - from) / Math.max(0.001, to - from)) * width;
  const y = (value: number) => (highest === lowest ? height / 2 : inset + ((highest - value) / (highest - lowest)) * (height - 2 * inset));
  const paths = (one: RobotSeries, until: number) => heldLine((one.times ?? []).map((at) => Math.max(from, at)), numbers(one), until).map((line) => ({
    key: line[0].x,
    // A point alone is drawn as a dot.
    d: line.map((point, index) => `${index === 0 ? 'M' : 'L'}${x(point.x).toFixed(1)} ${y(point.y).toFixed(1)}`).join('') + (line.length === 1 ? 'h0.1' : ''),
  }));
  const words = mine === null ? `${last}: ${t.programming.nothingInTime}` : t.programming.chart(last, short(mine.lowest), short(mine.highest));
  const span = (range: { lowest: number; highest: number }) => `${short(range.lowest)} – ${short(range.highest)}${series.unit ? ` ${series.unit}` : ''}`;
  return (
    <Panel testID={testID}>
      <View style={{ flexDirection: 'row', gap: space.s }}>
        <View style={{ flex: 1 }}>
          <Txt variant="small" style={{ fontWeight: '600' }}>{last}</Txt>
          {folder !== '' && <Txt variant="tiny" tone="muted">{folder}</Txt>}
        </View>
        <View style={{ alignItems: 'flex-end' }}>
          {mine !== null && <Txt variant="small" tone={second === undefined ? 'muted' : 'brand'}>{span(mine)}</Txt>}
          {others !== null && <Txt variant="small" tone="warn">{span(others)}</Txt>}
        </View>
      </View>
      {both.length === 0 ? <Txt variant="small" tone="muted">{t.programming.nothingInTime}</Txt> : (
        <View
          style={{ height }} onLayout={(event) => setWidth(event.nativeEvent.layout.width)} accessible accessibilityRole="image"
          accessibilityLabel={others === null ? words : r.compare.chart(words, short(others.lowest), short(others.highest))}
        >
          {width > 0 && (
            <Svg width={width} height={height}>
              {[inset, height - inset].map((at) => <Line key={at} x1={0} x2={width} y1={at} y2={at} stroke={colors.line} strokeWidth={1} />)}
              {marks.map((at, index) => <Line key={`mark${index}`} x1={x(at)} x2={x(at)} y1={0} y2={height} stroke={colors.line2} strokeWidth={1} />)}
              {/* The other one is dashed too, for whoever does not tell the two colours apart. */}
              {second !== undefined && paths(second.series, second.end).map(({ key, d }) => (
                <Path key={`second${key}`} fill="none" stroke={colors.amber} strokeWidth={2} strokeDasharray="5 3" strokeLinejoin="round" d={d} />
              ))}
              {paths(series, end).map(({ key, d }) => (
                <Path key={key} fill="none" stroke={colors.brand} strokeWidth={2} strokeLinejoin="round" strokeLinecap="round" d={d} />
              ))}
            </Svg>
          )}
        </View>
      )}
      <View style={styles.ends}>
        <Txt variant="tiny" tone="muted">{`${Math.round(from)} s`}</Txt>
        <Txt variant="tiny" tone="muted">{to === 0 ? t.programming.now : `${Math.round(to)} s`}</Txt>
      </View>
    </Panel>
  );
}

const styles = StyleSheet.create({ ends: { flexDirection: 'row', justifyContent: 'space-between' } });
