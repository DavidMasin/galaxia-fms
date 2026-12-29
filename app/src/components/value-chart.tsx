// One value over time. The line is broken where the robot said nothing.

import { useState } from 'react';
import { StyleSheet, View } from 'react-native';
import Svg, { Line, Path } from 'react-native-svg';
import type { RobotSeries } from '@/api/types';
import { heldLine, splitName } from '@/lib/programming';
import { t } from '@/strings';
import { space, useColors } from '@/theme';
import { Panel, Txt } from './ui';

const height = 110;
const inset = 6;

const short = (value: number) => String(Math.round(value * 100) / 100);

// from and to are the stretch of time that is shown, so that charts under one another have the same one. The last value
// holds until end, which is when the robot was last heard.
export function ValueChart({ series, from, to, end, testID }: { series: RobotSeries; from: number; to: number; end: number; testID?: string }) {
  const colors = useColors();
  const [width, setWidth] = useState(0);
  const values = (series.values ?? []).map((value) => (typeof value === 'boolean' ? Number(value) : value));
  const known = values.filter((value): value is number => value !== null && Number.isFinite(value));
  const lowest = known.reduce((a, b) => Math.min(a, b), Infinity);
  const highest = known.reduce((a, b) => Math.max(a, b), -Infinity);
  const { last, folder } = splitName(series.name);
  const span = highest - lowest || 1;
  const x = (seconds: number) => ((seconds - from) / Math.max(0.001, to - from)) * width;
  const y = (value: number) => (highest === lowest ? height / 2 : inset + ((highest - value) / span) * (height - 2 * inset));
  return (
    <Panel testID={testID}>
      <View style={{ flexDirection: 'row', gap: space.s }}>
        <View style={{ flex: 1 }}>
          <Txt variant="small" style={{ fontWeight: '600' }}>{last}</Txt>
          {folder !== '' && <Txt variant="tiny" tone="muted">{folder}</Txt>}
        </View>
        {known.length > 0 && <Txt variant="small" tone="muted">{`${short(lowest)} – ${short(highest)}${series.unit ? ` ${series.unit}` : ''}`}</Txt>}
      </View>
      {known.length === 0 ? <Txt variant="small" tone="muted">{t.programming.nothingInTime}</Txt> : (
        <View
          style={{ height }} onLayout={(event) => setWidth(event.nativeEvent.layout.width)} accessible accessibilityRole="image"
          accessibilityLabel={t.programming.chart(last, short(lowest), short(highest))}
        >
          {width > 0 && (
            <Svg width={width} height={height}>
              {[inset, height - inset].map((at) => <Line key={at} x1={0} x2={width} y1={at} y2={at} stroke={colors.line} strokeWidth={1} />)}
              {heldLine((series.times ?? []).map((at) => Math.max(from, at)), values, end).map((line) => (
                <Path
                  key={line[0].x} fill="none" stroke={colors.brand} strokeWidth={2} strokeLinejoin="round" strokeLinecap="round"
                  // A point alone is drawn as a dot.
                  d={line.map((point, index) => `${index === 0 ? 'M' : 'L'}${x(point.x).toFixed(1)} ${y(point.y).toFixed(1)}`).join('') + (line.length === 1 ? 'h0.1' : '')}
                />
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
