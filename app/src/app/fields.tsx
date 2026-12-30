// The first screen, and the way to another field: the fields this phone knows, and how to find a new one.

import { type Href, router, useIsFocused } from 'expo-router';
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
import { askField, type FoundField, useOnline, useSession } from '@/store/session';
import { demoSaved } from '@/lib/demo';
import { enterField } from '@/lib/enter-field';
import type { SavedField } from '@/store/storage';
import { sortNearby } from '@/lib/again-at';
import { t } from '@/strings';
import { demoWords, firstWords } from '@/strings/app-first';
import { space } from '@/theme';
import { fieldColor } from '@/theme/field-colors';

// Often while somebody waits for it, and seldom on a screen that was left open.
const lookEveryMs = 4000;
const lookSeldomMs = 20000;
const lookOftenForMs = 90000;

const failureOf = (failure: unknown): Trouble => ({ text: messageOf(failure), settings: false, waiting: false });

const go = (signedIn: boolean, field: SavedField) => (signedIn ? enterField(field) : router.push('/login'));

export default function Fields() {
  const { fields, addField, chooseField, forgetField, field, demo, startDemo, leaveDemo } = useSession();
  const { online } = useOnline();
  // The connection can come back just as somebody presses a button on the lower half of this screen. So what was once shown
  // there stays while the screen is open, and what goes leaves its room: a shorter page would move under the finger.
  const [wasAway, setWasAway] = useState(!online);
  if (!online && !wasAway) {
    setWasAway(true);
  }
  const [lowerHeight, setLowerHeight] = useState(0);
  const [address, setAddress] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | undefined>();
  const [trouble, setTrouble] = useState<Trouble | null>(null);
  const [around, setAround] = useState<Awaited<ReturnType<typeof lookAround>> | null>(null);
  const mounted = useRef(true);

  const look = useCallback(async () => {
    if (demo) {
      return; // The demo asks nobody anything, not even who is there.
    }
    const now = await lookAround();
    if (mounted.current) {
      setAround(now);
    }
  }, [demo]);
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
    const before = fields.find((known) => known.id === info.id);
    const added = await addField(host, info);
    await go(await chooseField(added), { ...added, role: before?.role });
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
  if (demo) {
    return (
      <Screen id="fields">
        <Notice tone="warn" title={demoWords.insideTitle} text={demoWords.inside} testID="fields.insideDemo">
          <Button title={demoWords.leaveIt} kind="primary" onPress={leaveDemo} testID="fields.leaveDemo" />
        </Notice>
      </Screen>
    );
  }
  const { here, others: found } = sortNearby<FieldNearby>(fields, around?.found ?? []);
  // A known field is opened where it answers now, which can be another address than the last time. The one that is connected
  // stays where it is, also when it is seen at a second address.
  const isConnected = (known: SavedField) => known.id === field?.id && online;
  const addressOf = (known: SavedField) => (isConnected(known) ? known.host : here.get(known.id) ?? known.host);
  const openKnown = async (known: SavedField) => {
    const next = { ...known, host: addressOf(known) };
    await go(await chooseField(next), next);
  };
  const stateOf = (known: SavedField) => (
    isConnected(known) ? t.connect.now : here.has(known.id) ? firstWords.here : ago(new Date(known.usedAt).toISOString())
  );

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
                detail={`${addressOf(known)}, ${stateOf(known)}`}
                onPress={() => openKnown(known).catch((failure) => setTrouble(failureOf(failure)))}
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
      <View
        style={{ gap: space.xl, minHeight: lowerHeight }}
        onLayout={({ nativeEvent: { layout } }) => setLowerHeight((before) => Math.max(before, Math.ceil(layout.height)))}
      >
        {/* Only a press leads into the demo, never a connection that failed, and nobody gets in while a field is there. */}
        {wasAway && (
          <Section title={demoWords.section} note={demoWords.offerNote}>
            <Button
              title={demoWords.offer} testID="fields.demo" disabled={online}
              onPress={() => {
                startDemo();
                enterField(demoSaved);
              }}
            />
          </Section>
        )}
        {wasAway && (
          <Section note={firstWords.stopwatchNote}>
            <Button title={firstWords.stopwatch} icon="timer" onPress={() => router.push('/stopwatch' as Href)} testID="fields.stopwatch" />
          </Section>
        )}
        {/* Last: it comes and goes by itself, and must not move what somebody is about to press. */}
        {around !== null && around.trouble !== null && trouble === null
          ? <TroubleNotice trouble={around.trouble} trying testID="fields.trouble" />
          : fields.length === 0 && <Notice tone="brand" text={t.connect.wifi} />}
      </View>
    </Screen>
  );
}
