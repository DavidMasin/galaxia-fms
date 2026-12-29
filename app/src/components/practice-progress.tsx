// How a driver goes on from run to run, one chart for each thing that was driven.

import { useState } from 'react';
import { StyleSheet, View } from 'react-native';
import Svg, { Circle, Line, Path } from 'react-native-svg';
import type { GameView, PracticeRun } from '@/api/types';
import { type Progress, progressOf } from '@/lib/practice-results';
import { dayAndTime } from '@/lib/words';
import { t } from '@/strings/app-practice';
import { space, useColors } from '@/theme';
import { resultText } from './practice-result';
import { Choices, Panel, Section, Txt } from './ui';

const height = 170;
const edge = 14;

const nameOf = (line: Progress) => (line.measure === 'cycle' ? t.averageCycle(line.name) : line.name);

function valueText(line: Progress, value: number, text?: string): string {
  return line.measure === 'cycle' ? t.secondsLong(value.toFixed(1)) : resultText({ value, unit: line.measure, text });
}

// The runs of one driver, the newest first.
export function DriverProgress({ game, runs }: { game: Pick<GameView, 'alliances'> | undefined; runs: PracticeRun[] }) {
  const lines = progressOf(game, runs);
  const [chosen, setChosen] = useState<string>();
  const line = lines.find(({ key }) => key === chosen) ?? lines[0];
  return (
    <Section title={t.progress}>
      {line === undefined ? <Panel><Txt variant="small" tone="muted" testID="progress.none">{t.tooFew}</Txt></Panel> : (
        <>
          {lines.length > 1 && (
            <Choices
              label={t.progress} testID="progress.what" selected={line.key} onSelect={setChosen}
              choices={lines.map((one) => ({ id: one.key, name: nameOf(one) }))}
            />
          )}
          <ProgressChart key={line.key} line={line} />
        </>
      )}
    </Section>
  );
}

function ProgressChart({ line }: { line: Progress }) {
  const colors = useColors();
  const [width, setWidth] = useState(0);
  const [at, setAt] = useState<number | null>(null);
  const { points, best } = line;
  const last = points.length - 1;
  const values = points.map(({ value }) => value);
  const [low, high] = [Math.min(...values), Math.max(...values)];
  const x = (index: number) => edge + (index / last) * Math.max(0, width - 2 * edge);
  const y = (value: number) => (high === low ? height / 2 : edge + ((high - value) / (high - low)) * (height - 2 * edge));
  const shown = at === null ? null : points[Math.min(at, last)];
  const said = (index: number) => valueText(line, points[index].value, points[index].text);
  const read = (place: number) => (
    setAt(Math.max(0, Math.min(last, Math.round(((place - edge) / Math.max(1, width - 2 * edge)) * last)))));
  return (
    <Panel testID="progress.chart">
      <Txt variant="small" style={{ fontWeight: '600' }}>{nameOf(line)}</Txt>
      {/* Of one height, whether a run is read or not. */}
      <Txt variant="small" tone="muted" testID="progress.value">
        {shown === null ? `${t.bestLabel} ${said(best)}, ${t.lastLabel.toLowerCase()} ${said(last)}`
          : `${dayAndTime(shown.run.startedAt)}: ${valueText(line, shown.value, shown.text)}`}
      </Txt>
      <View
        style={{ height }} onLayout={(event) => setWidth(event.nativeEvent.layout.width)} accessible accessibilityRole="image"
        accessibilityLabel={t.chart(nameOf(line), points.length, said(best), said(last))}
        onStartShouldSetResponder={() => true} onMoveShouldSetResponder={() => true}
        onResponderGrant={(event) => read(event.nativeEvent.locationX)} onResponderMove={(event) => read(event.nativeEvent.locationX)}
      >
        {width > 0 && (
          // The finger is read on the view around it, so that its place is always counted from the same corner.
          <View pointerEvents="none" style={StyleSheet.absoluteFill}>
            <Svg width={width} height={height}>
              {(high === low ? [high] : [high, low]).map((value) => (
                <Line key={value} x1={0} x2={width} y1={y(value)} y2={y(value)} stroke={colors.line} strokeWidth={1} />
              ))}
              {at !== null && <Line x1={x(Math.min(at, last))} x2={x(Math.min(at, last))} y1={0} y2={height} stroke={colors.line2} strokeWidth={1} />}
              <Path
                fill="none" stroke={colors.brand} strokeWidth={2} strokeLinejoin="round" strokeLinecap="round"
                d={points.map(({ value }, index) => `${index === 0 ? 'M' : 'L'}${x(index).toFixed(1)} ${y(value).toFixed(1)}`).join('')}
              />
              {points.map(({ run, value }, index) => (points.length <= 20 || index === best || index === last) && (
                <Circle
                  key={run.id} cx={x(index)} cy={y(value)} r={index === best ? 7 : 4} fill={index === best ? colors.green : colors.brand}
                  stroke={colors.panel} strokeWidth={2}
                />
              ))}
            </Svg>
          </View>
        )}
      </View>
      <View style={{ flexDirection: 'row', gap: space.s }}>
        <Txt variant="tiny" tone="muted" style={{ flex: 1 }}>{dayAndTime(points[0].run.startedAt)}</Txt>
        <Txt variant="tiny" tone="muted">{dayAndTime(points[last].run.startedAt)}</Txt>
      </View>
      <Txt variant="tiny" tone="muted">{`${line.better === 'more' ? t.moreIsBetter : t.lessIsBetter} ${t.readHint}`}</Txt>
    </Panel>
  );
}
