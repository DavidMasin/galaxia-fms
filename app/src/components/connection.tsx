import { router } from 'expo-router';
import { useEffect, useState } from 'react';
import { StyleSheet, View } from 'react-native';
import { useOnline, useSession } from '@/store/session';
import { t } from '@/strings';
import { space, useColors } from '@/theme';
import { Icon } from './icon';
import { Button, Txt } from './ui';

// Says at the foot of every screen that the field does not answer, so that nobody takes old values for new ones.
export function ConnectionBanner() {
  const colors = useColors();
  const { field, otherField } = useSession();
  const { online, everOnline } = useOnline();
  // The first connection takes a moment, which is nothing to report.
  const [waited, setWaited] = useState(false);
  useEffect(() => {
    if (online) {
      setWaited(false);
      return undefined;
    }
    const timer = setTimeout(() => setWaited(true), everOnline ? 0 : 1500);
    return () => clearTimeout(timer);
  }, [online, everOnline]);
  if (online || !waited || field === null) {
    return null;
  }
  return (
    <View
      testID="connection.lost" accessibilityRole="alert" accessibilityLiveRegion="polite"
      style={[styles.banner, { backgroundColor: colors.panel2, borderColor: colors.amber }]}
    >
      <Icon name="noWifi" color={colors.amber} />
      <View style={{ flex: 1 }}>
        <Txt variant="small" style={{ fontWeight: '600' }}>
          {otherField === null ? t.connection.lost(field.name) : (otherField.id === field.id ? t.connection.unproven(field.name) : t.connection.other(otherField.name))}
        </Txt>
        <Txt variant="tiny" tone="muted">
          {otherField !== null ? (otherField.id === field.id ? t.errors.otherCertificate : t.connection.otherHint(field.name)) : everOnline ? t.connection.old : t.connection.wifi}
        </Txt>
      </View>
      <Button small title={t.connection.fields} onPress={() => router.push('/fields')} testID="connection.fields" />
    </View>
  );
}

const styles = StyleSheet.create({
  banner: {
    flexDirection: 'row', alignItems: 'center', gap: space.m, padding: space.m, paddingHorizontal: space.l,
    borderTopWidth: 2,
  },
});
