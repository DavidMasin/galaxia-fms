import { Pressable, StyleSheet, View } from 'react-native';
import { useSession } from '@/store/session';
import { useAsk } from '@/store/dialog';
import { t } from '@/strings';
import { demoWords } from '@/strings/app-first';
import { space, target, useColors } from '@/theme';
import { fieldColor } from '@/theme/field-colors';
import { Txt } from './ui';

// Says over the stop which field this is, on a phone that knows more than one, so that nobody starts or stops the
// wrong one. In the demo it says that, and is the way out.
export function FieldLine() {
  const colors = useColors();
  const { field, fields, demo, leaveDemo } = useSession();
  const ask = useAsk();
  if (demo) {
    return (
      <View testID="demo.line" style={[styles.line, styles.demo, { backgroundColor: colors.bg2, borderTopColor: colors.amber }]}>
        <Txt variant="small" style={{ fontWeight: '600', flexShrink: 1 }} maxFontSizeMultiplier={1.4}>{demoWords.line}</Txt>
        <Pressable
          testID="demo.leave" accessibilityRole="button" accessibilityLabel={demoWords.leaveTitle} 
          onPress={() => ask({ title: demoWords.leaveTitle, text: demoWords.leaveText, confirm: demoWords.leave, onConfirm: leaveDemo })}
          style={({ pressed }) => [styles.leave, pressed && { opacity: 0.6 }]}
        >
          <Txt variant="small" maxFontSizeMultiplier={1.4} style={{ fontWeight: '700', color: colors.brandText }}>{demoWords.leave}</Txt>
        </Pressable>
      </View>
    );
  }
  if (field === null || fields.length < 2) {
    return null;
  }
  const color = fieldColor(fields.find((known) => known.id === field.id)?.color);
  return (
    <View
      testID="field.line" accessible accessibilityLabel={t.connection.on(field.name)}
      style={[styles.line, { backgroundColor: colors.bg2, borderTopColor: color }]}
    >
      <View style={[styles.dot, { backgroundColor: color }]} />
      <Txt variant="tiny" style={{ fontWeight: '600', flexShrink: 1 }} numberOfLines={1}>{field.name}</Txt>
    </View>
  );
}

const styles = StyleSheet.create({
  line: {
    flexDirection: 'row', alignItems: 'center', justifyContent: 'center', gap: space.s, borderTopWidth: 3,
    paddingVertical: space.xs, paddingHorizontal: space.l,
  },
  demo: { justifyContent: 'space-between', paddingVertical: 0 },
  leave: { minHeight: target.normal, minWidth: target.normal, alignItems: 'flex-end', justifyContent: 'center', paddingLeft: space.m },
  dot: { width: 10, height: 10, borderRadius: 5 },
});
