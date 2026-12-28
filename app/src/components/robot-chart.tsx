// A robot's battery through a match. Where the robot was not connected there is no line but a grey stretch.

import { useState } from 'react';
import { StyleSheet, View } from 'react-native';
import Svg, { Line, Path, Rect } from 'react-native-svg';
import { outages, pieces, type RobotLog } from '@/lib/robot-log';
import { t } from '@/strings';
import { space, useColors } from '@/theme';
import { Panel, Txt } from './ui';

const height = 170;
const axis = 34; // The room for the volts at the left.
const inset = 8;

export function BatteryChart({ log, risk }: { log: RobotLog; risk: number }) {
  const colors = useColors();
  const [width, setWidth] = useState(0);
  const [at, setAt] = useState<number | null>(null);
  const { time, battery } = log.samples;
  const volts = battery.filter((value): value is number => value !== null);
  if (volts.length === 0 || time.length < 2) {
    return <Panel><Txt variant="small" tone="muted">{t.robotLog.noSamples}</Txt></Panel>;
  }
  const lowest = Math.min(...volts);
  const low = Math.floor(Math.min(lowest, risk) - 0.5);
  const high = Math.ceil(Math.max(...volts, risk + 1));
  const [first, last] = [time[0], time[time.length - 1]];
  const plot = Math.max(1, width - axis - inset);
  const x = (seconds: number) => axis + ((seconds - first) / Math.max(1, last - first)) * plot;
  const y = (value: number) => inset + ((high - value) / (high - low)) * (height - 2 * inset);
  const away = outages(log);

  const read = (place: number) => {
    const seconds = first + ((place - axis) / plot) * (last - first);
    let nearest = 0;
    time.forEach((sample, index) => {
      if (Math.abs(sample - seconds) < Math.abs(time[nearest] - seconds)) {
        nearest = index;
      }
    });
    setAt(nearest);
  };
  const shown = at === null ? null : { seconds: time[at], value: battery[at] };
  return (
    <Panel testID="robot.chart">
      <View style={styles.head}>
        <Txt variant="small" style={{ fontWeight: '600', flex: 1 }}>{t.robotLog.battery}</Txt>
        <Txt variant="small" tone="muted" testID="robot.chart.value">
          {shown === null ? `${lowest.toFixed(1)}–${Math.max(...volts).toFixed(1)} V`
            : `${shown.value === null ? t.robotLog.away : `${shown.value.toFixed(2)} V`} ${t.robotLog.at(shown.seconds.toFixed(0))}`}
        </Txt>
      </View>
      <View
        style={{ height }} onLayout={(event) => setWidth(event.nativeEvent.layout.width)}
        accessible accessibilityRole="image" accessibilityLabel={t.robotLog.chart(lowest.toFixed(1), away.length)}
        onStartShouldSetResponder={() => true} onMoveShouldSetResponder={() => true}
        onResponderGrant={(event) => read(event.nativeEvent.locationX)}
        onResponderMove={(event) => read(event.nativeEvent.locationX)}
      >
        {width > 0 && (
          // The finger is read on the view around it, so that its place is always counted from the same corner.
          <View pointerEvents="none" style={StyleSheet.absoluteFill}>
            <Svg width={width} height={height}>
              {away.map(({ from, to }) => (
                <Rect key={from} x={x(from)} y={inset} width={Math.max(2, x(to) - x(from))} height={height - 2 * inset} fill={colors.line} />
              ))}
              {[low, high].map((value) => (
                <Line key={value} x1={axis} x2={width - inset} y1={y(value)} y2={y(value)} stroke={colors.line} strokeWidth={1} />
              ))}
              <Line x1={axis} x2={width - inset} y1={y(risk)} y2={y(risk)} stroke={colors.red} strokeWidth={1} strokeDasharray="4 4" />
              {pieces(time, battery).map((line) => (
                <Path
                  key={line[0].x} fill="none" stroke={colors.brand} strokeWidth={2} strokeLinejoin="round" strokeLinecap="round"
                  d={line.map((point, index) => `${index === 0 ? 'M' : 'L'}${x(point.x).toFixed(1)} ${y(point.y).toFixed(1)}`).join('')}
                />
              ))}
              {shown !== null && (
                <Line x1={x(shown.seconds)} x2={x(shown.seconds)} y1={inset} y2={height - inset} stroke={colors.text} strokeWidth={1} />
              )}
            </Svg>
            {[low, risk, high].map((value) => (
              <Txt key={value} variant="tiny" tone="muted" maxFontSizeMultiplier={1.1} style={[styles.tick, { top: y(value) - 9 }]}>
                {String(value)}
              </Txt>
            ))}
          </View>
        )}
      </View>
      <View style={[styles.head, { paddingLeft: axis }]}>
        <Txt variant="tiny" tone="muted" style={{ flex: 1 }}>{`${Math.round(first)} s`}</Txt>
        <Txt variant="tiny" tone="muted">{`${Math.round(last)} s`}</Txt>
      </View>
      <Txt variant="tiny" tone="muted">{`${t.robotLog.chartNote} ${t.robotLog.low(String(risk))}.`}</Txt>
    </Panel>
  );
}

const styles = StyleSheet.create({
  head: { flexDirection: 'row', gap: space.s },
  tick: { position: 'absolute', left: 0, width: axis - 6, textAlign: 'right', fontVariant: ['tabular-nums'] },
});
