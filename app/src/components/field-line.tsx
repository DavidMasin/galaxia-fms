import { StyleSheet, View } from 'react-native';
import { useSession } from '@/store/session';
import { t } from '@/strings';
import { space, useColors } from '@/theme';
import { fieldColor } from '@/theme/field-colors';
import { Txt } from './ui';

// Says over the stop which field this is, on a phone that knows more than one, so that nobody starts or stops the
// wrong one.
export function FieldLine() {
  const colors = useColors();
  const { field, fields } = useSession();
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
  dot: { width: 10, height: 10, borderRadius: 5 },
});
