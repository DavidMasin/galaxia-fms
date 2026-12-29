// The first screen, and the way to another field: the fields this phone knows, and how to find a new one.

import { router, useIsFocused } from 'expo-router';
import { useCallback, useEffect, useRef, useState } from 'react';
import { View } from 'react-native';
import { messageOf } from '@/api/client';
import { Mark } from '@/components/mark';
import { TroubleNotice } from '@/components/trouble';
import { Button, Field, Figure, List, Notice, Row, Screen, Section, Txt } from '@/components/ui';
import { parseAddress, usualAddress } from '@/lib/address';
import { useAgain } from '@/lib/use-again';
import { ago } from '@/lib/words';
import { explain, type FieldNearby, lookAround, type Trouble } from '@/store/find';
import { askField, type FoundField, useSession } from '@/store/session';
import { enterField } from '@/lib/enter-field';
import { t } from '@/strings';
import { space } from '@/theme';
import { fieldColor } from '@/theme/field-colors';

// Often while somebody waits for it, and seldom on a screen that was left open.
const lookEveryMs = 4000;
const lookSeldomMs = 20000;
const lookOftenForMs = 90000;

const failureOf = (failure: unknown): Trouble => ({ text: messageOf(failure), settings: false, waiting: false });

const go = (signedIn: boolean) => (signedIn ? enterField() : router.push('/login'));

export default function Fields() {
  const { fields, addField, chooseField, forgetField, live, field } = useSession();
  const [address, setAddress] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | undefined>();
  const [trouble, setTrouble] = useState<Trouble | null>(null);
  const [around, setAround] = useState<Awaited<ReturnType<typeof lookAround>> | null>(null);
  const mounted = useRef(true);

  const look = useCallback(async () => {
    const now = await lookAround();
    if (mounted.current) {
      setAround(now);
    }
  }, []);
  useEffect(() => {
    mounted.current = true;
    look();
    return () => {
      mounted.current = false;
    };
  }, [look]);
  // The first round often finds nothing: iOS is still asking whether the app may use the local network, or the phone is
  // not on the field's Wi-Fi yet.
  const focused = useIsFocused();
  const [everyMs, setEveryMs] = useState(lookEveryMs);
  useEffect(() => {
    if (!focused) {
      return undefined;
    }
    setEveryMs(lookEveryMs);
    const timer = setTimeout(() => setEveryMs(lookSeldomMs), lookOftenForMs);
    return () => clearTimeout(timer);
  }, [focused]);
  useAgain(look, everyMs, focused);

  const open = async (host: string, info: FoundField) => {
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
    setTrouble(null);
    try {
      await open(host, await askField(host));
    } catch (failure) {
      setTrouble(await explain(failure, host));
    } finally {
      setBusy(false);
    }
  };
  const isNew = ({ host, info }: FieldNearby) => !fields.some((known) => known.id === info.id && known.host === host);
  const found = (around?.found ?? []).filter(isNew);

  return (
    <Screen id="fields">
      <View style={{ alignItems: 'center', gap: space.s, paddingVertical: space.l }}>
        <Mark size={112} />
        <Figure size={32}>{t.appName}</Figure>
        <Txt tone="muted" style={{ textAlign: 'center' }}>{t.connect.intro}</Txt>
      </View>

      {fields.length > 0 && (
        <Section title={t.connect.known}>
          <List>
            {fields.map((known) => (
              <Row
                key={known.id} testID={`field.${known.id}`} title={known.name} icon="field"
                iconColor={fields.length > 1 ? fieldColor(known.color) : undefined}
                detail={`${known.host}, ${known.id === field?.id && live !== null ? t.connect.now : ago(new Date(known.usedAt).toISOString())}`}
                onPress={async () => go(await chooseField(known))}
                right={<Button small title={t.remove} label={t.connect.removeLabel(known.name)} onPress={() => forgetField(known)} />}
              />
            ))}
          </List>
        </Section>
      )}

      <Section title={t.connect.add}>
        {/* There from the start and as high as a field, so that one that is found moves no button away from under a finger. */}
        <List>
          {found.length === 0
            ? <Row testID="fields.looking" icon="radio" title={t.connect.looking} detail={t.connect.lookingHint} />
            : found.map(({ host, info }) => (
              <Row
                key={info.id} testID="field.found" icon="radio" title={info.name || t.connect.unnamedField}
                detail={t.connect.foundAt(host)} onPress={() => open(host, info).catch((failure) => setTrouble(failureOf(failure)))}
              />
            ))}
        </List>
        <Button title={t.connect.scan} icon="scan" kind="primary" onPress={() => router.push('/scan')} testID="fields.scan" />
        <Field
          label={t.connect.address} testID="fields.address" value={address} onChangeText={setAddress}
          placeholder={usualAddress} autoCapitalize="none" autoCorrect={false} keyboardType="url" returnKeyType="go"
          onSubmitEditing={connect} error={error} hint={t.connect.addressHint}
        />
        <Button title={t.connect.connect} onPress={connect} busy={busy} disabled={address.trim() === ''} testID="fields.connect" />
        {trouble !== null && <TroubleNotice trouble={trouble} testID="fields.error" />}
        <Button title={t.connect.haveCode} onPress={() => router.push('/join')} testID="fields.join" />
      </Section>
      {around !== null && around.trouble !== null && trouble === null
        ? <TroubleNotice trouble={around.trouble} trying testID="fields.trouble" />
        : fields.length === 0 && <Notice tone="brand" text={t.connect.wifi} />}
    </Screen>
  );
}
