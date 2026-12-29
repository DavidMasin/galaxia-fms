import { router } from 'expo-router';
import { type ReactNode, useEffect, useRef, useState } from 'react';
import { Linking, StyleSheet, View } from 'react-native';
import { FieldError } from '@/api/client';
import { useAgain } from '@/lib/use-again';
import { explain, findAgain, type Trouble } from '@/store/find';
import { isOpen, useOnline, useSession } from '@/store/session';
import { t } from '@/strings';
import { space, useColors } from '@/theme';
import { Icon } from './icon';
import { Button, Txt } from './ui';

// Says at the foot of every screen that the field does not answer, so that nobody takes old values for new ones.
export function ConnectionBanner() {
  const { field, otherField, addField, chooseField, moveField } = useSession();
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
  // A break is mostly over before the reason is known, so it is looked for only when it lasts.
  const [trouble, setTrouble] = useState<Trouble | null>(null);
  const lasting = !online && waited && field !== null && otherField === null;
  const looking = !online && waited && field !== null;
  const stillLooking = useRef(looking);
  useAgain(async () => {
    setTrouble(await explain(new FieldError(0, t.errors.noAnswer), field!.host, field!.cert));
  }, 5000, lasting);
  // The field's computer may have got another address. Then the phone goes on there, still signed in.
  useAgain(async () => {
    const host = await findAgain(field!);
    if (host !== null && stillLooking.current) {
      moveField(host);
    }
  }, 5000, looking);
  useEffect(() => {
    stillLooking.current = looking;
    if (!lasting) {
      setTrouble(null);
    }
  }, [lasting, looking]);
  if (online || !waited || field === null) {
    return null;
  }
  // The same computer, with a Galaxia that has accounts now: that is the way on, not another field.
  const updated = isOpen(field) && otherField !== null && !isOpen(otherField) ? otherField : null;
  if (updated !== null) {
    return (
      <Banner title={t.connection.accountsNow(updated.name)} text={t.connection.accountsHint}>
        <Button
          small title={t.connection.signIn} testID="connection.signIn"
          onPress={async () => {
            await chooseField(await addField(field.host, updated));
          }}
        />
      </Banner>
    );
  }
  const title = otherField === null ? t.connection.lost(field.name)
    : otherField.id === field.id ? t.connection.unproven(field.name) : t.connection.other(otherField.name);
  const text = otherField !== null
    ? (otherField.id === field.id ? t.errors.otherCertificate : t.connection.otherHint(field.name))
    : trouble !== null ? trouble.text : everOnline ? t.connection.old : t.connection.wifi;
  return (
    <Banner title={title} text={text}>
      {trouble?.settings
        ? <Button small title={t.noAnswer.settings} onPress={() => Linking.openSettings()} testID="connection.settings" />
        : <Button small title={t.connection.fields} onPress={() => router.push('/fields')} testID="connection.fields" />}
    </Banner>
  );
}

function Banner({ title, text, children }: { title: string; text: string; children: ReactNode }) {
  const colors = useColors();
  return (
    <View
      testID="connection.lost" accessibilityRole="alert" accessibilityLiveRegion="polite"
      style={[styles.banner, { backgroundColor: colors.panel2, borderColor: colors.amber }]}
    >
      <Icon name="noWifi" color={colors.amber} />
      <View style={{ flex: 1 }}>
        <Txt variant="small" style={{ fontWeight: '600' }}>{title}</Txt>
        <Txt variant="tiny" tone="muted">{text}</Txt>
      </View>
      {children}
    </View>
  );
}

const styles = StyleSheet.create({
  banner: {
    flexDirection: 'row', alignItems: 'center', gap: space.m, padding: space.m, paddingHorizontal: space.l,
    borderTopWidth: 2,
  },
});
