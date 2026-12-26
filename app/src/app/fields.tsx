// The first screen, and the way to another field: the fields this phone knows, and how to find a new one.

import { Image } from 'expo-image';
import { router } from 'expo-router';
import { useEffect, useRef, useState } from 'react';
import { useColorScheme, View } from 'react-native';
import { messageOf } from '@/api/client';
import type { FieldInfo } from '@/api/types';
import { Button, Field, Figure, List, Notice, Row, Screen, Section, Txt } from '@/components/ui';
import { parseAddress, usualAddress } from '@/lib/address';
import { ago } from '@/lib/words';
import { askField, useSession } from '@/store/session';
import { enterField } from '@/lib/enter-field';
import { t } from '@/strings';
import { space } from '@/theme';

// Where a field's computer is when nobody changed anything. The name works where the phone may ask for names.
const likelyAddresses = [usualAddress, 'galaxiafms.local:8080'];

const go = (signedIn: boolean) => (signedIn ? enterField() : router.push('/login'));

export default function Fields() {
  const { fields, addField, chooseField, forgetField, live, field } = useSession();
  const dark = useColorScheme() !== 'light';
  const [address, setAddress] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | undefined>();
  const [found, setFound] = useState<{ host: string; info: FieldInfo } | null>(null);
  const [looking, setLooking] = useState(true);
  const mounted = useRef(true);

  useEffect(() => {
    mounted.current = true;
    let waiting = likelyAddresses.length;
    for (const host of likelyAddresses) {
      askField(host, 3000)
        .then((info) => mounted.current && setFound((before) => before ?? { host, info }))
        .catch(() => undefined)
        .finally(() => {
          waiting--;
          if (waiting === 0 && mounted.current) {
            setLooking(false);
          }
        });
    }
    return () => {
      mounted.current = false;
    };
  }, []);

  const open = async (host: string, info: FieldInfo) => {
    const added = await addField(host, info);
    const inside = await chooseField(added);
    go(inside);
  };
  const connect = async () => {
    const host = parseAddress(address);
    if (host === null) {
      setError(t.connect.badAddress);
      return;
    }
    setBusy(true);
    setError(undefined);
    try {
      await open(host, await askField(host));
    } catch (failure) {
      setError(messageOf(failure));
    } finally {
      setBusy(false);
    }
  };
  const isNew = found !== null && !fields.some((known) => known.id === found.info.id && known.host === found.host);

  return (
    <Screen id="fields">
      <View style={{ alignItems: 'center', gap: space.s, paddingVertical: space.l }}>
        <Image
          source={dark ? require('@assets/icons/mark-on-dark.png') : require('@assets/icons/mark-on-light.png')}
          style={{ width: 112, height: 112 }} accessibilityLabel="Galaxia FMS"
        />
        <Figure size={32}>{t.appName}</Figure>
        <Txt tone="muted" style={{ textAlign: 'center' }}>{t.connect.intro}</Txt>
      </View>

      {fields.length > 0 && (
        <Section title={t.connect.known}>
          <List>
            {fields.map((known) => (
              <Row
                key={known.id} testID={`field.${known.id}`} title={known.name} icon="field"
                detail={`${known.host}, ${known.id === field?.id && live !== null ? t.connect.now : ago(new Date(known.usedAt).toISOString())}`}
                onPress={async () => go(await chooseField(known))}
                right={<Button small title={t.remove} label={t.connect.removeLabel(known.name)} onPress={() => forgetField(known)} />}
              />
            ))}
          </List>
        </Section>
      )}

      <Section title={t.connect.add}>
        {isNew && (
          <List>
            <Row
              testID="field.found" icon="radio" iconTone="good" title={found.info.name || t.connect.unnamedField}
              detail={t.connect.foundAt(found.host)} onPress={() => open(found.host, found.info)}
            />
          </List>
        )}
        <Button title={t.connect.scan} icon="scan" kind="primary" onPress={() => router.push('/scan')} testID="fields.scan" />
        <Field
          label={t.connect.address} testID="fields.address" value={address} onChangeText={setAddress}
          placeholder={usualAddress} autoCapitalize="none" autoCorrect={false} keyboardType="url" returnKeyType="go"
          onSubmitEditing={connect} error={error} hint={looking ? t.connect.looking : t.connect.addressHint}
        />
        <Button title={t.connect.connect} onPress={connect} busy={busy} disabled={address.trim() === ''} testID="fields.connect" />
        <Button title={t.connect.haveCode} onPress={() => router.push('/join')} testID="fields.join" />
      </Section>
      {fields.length === 0 && <Notice tone="brand" text={t.connect.wifi} />}
    </Screen>
  );
}
