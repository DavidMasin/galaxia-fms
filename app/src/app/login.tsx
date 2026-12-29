import { router } from 'expo-router';
import { type ComponentRef, useCallback, useEffect, useRef, useState } from 'react';
import { type TextInput, View } from 'react-native';
import { FieldClient } from '@/api/client';
import type { Account } from '@/api/types';
import { CheckCode } from '@/components/check-code';
import { Mark } from '@/components/mark';
import { TroubleNotice } from '@/components/trouble';
import { useAgain } from '@/lib/use-again';
import { explain, type Trouble } from '@/store/find';
import { Button, Field, Notice, Panel, Screen, Section, Txt } from '@/components/ui';
import { askField, deviceName, type FoundField, useSession } from '@/store/session';
import { enterField, learnField } from '@/lib/enter-field';
import { t } from '@/strings';
import { space } from '@/theme';

export default function Login() {
  const { field, signedIn, signedOut, chooseField } = useSession();
  const [info, setInfo] = useState<FoundField | null>(null);
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<Trouble | null>(null);
  // The field did not answer when this screen asked who is there. It goes on asking.
  const [away, setAway] = useState<Trouble | null>(null);
  const passwordInput = useRef<ComponentRef<typeof TextInput>>(null);
  const host = field?.host;
  const cert = field?.cert;
  const id = field?.id;

  const latest = useRef({ field, chooseField });
  useEffect(() => {
    latest.current = { field, chooseField };
  });
  const askWho = useCallback(async () => {
    if (host === undefined) {
      return;
    }
    const isStill = () => latest.current.field?.id === id && latest.current.field?.host === host;
    try {
      const now = await askField(host, cert);
      if (!isStill()) {
        return;
      }
      setInfo(now);
      setAway(null);
      if (!cert && now.cert !== '' && now.id === id) {
        // Saved by an app from before HTTPS: from here on it is this certificate.
        await latest.current.chooseField({ ...latest.current.field!, cert: now.cert });
      }
    } catch (failure) {
      const reason = await explain(failure, host, cert);
      if (isStill()) {
        setAway(reason);
      }
    }
  }, [id, host, cert]);
  useEffect(() => {
    setInfo(null);
    setAway(null);
    askWho();
  }, [askWho]);
  useAgain(askWho, 3000, info === null);
  if (field === null) {
    return null;
  }

  const signIn = async () => {
    setBusy(true);
    setError(null);
    try {
      // The password goes only to the field whose name is on the screen.
      const now = await askField(field.host, field.cert);
      setInfo(now);
      setAway(null);
      if (now.id !== field.id) {
        setError({ text: t.login.otherField(now.name), settings: false, waiting: false });
        return;
      }
      const answer = await new FieldClient(field.host, null, now.cert).post<{ token: string; account: Account }>(
        '/api/v1/auth/login', { username: username.trim(), password, device: deviceName() },
      );
      setPassword('');
      await learnField(field.id, new FieldClient(field.host, answer.token, now.cert), answer.account);
      await signedIn(field, answer.token, answer.account);
      await enterField({ id: field.id, role: answer.account.role });
    } catch (failure) {
      setError(await explain(failure, field.host, field.cert));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Screen id="login">
      <Panel style={{ flexDirection: 'row', alignItems: 'center', gap: space.l }}>
        <Mark size={64} />
        <View style={{ flex: 1 }}>
          <Txt variant="title">{field.name}</Txt>
          <Txt tone="muted">{field.host}</Txt>
          {!field.scanned && <CheckCode cert={field.cert} />}
        </View>
      </Panel>
      {signedOut && error === null && <Notice tone="warn" text={t.login.signedOut} />}
      {info?.canSetUp && (
        <Notice tone="brand" title={t.setup.offerTitle} text={t.setup.offer}>
          <Button small title={t.setup.title} onPress={() => router.push('/setup')} testID="login.setup" />
        </Notice>
      )}
      <Section>
        <Field
          label={t.login.username} testID="login.username" value={username} onChangeText={setUsername}
          autoCapitalize="none" autoCorrect={false} textContentType="username" autoComplete="username" returnKeyType="next"
          submitBehavior="submit" onSubmitEditing={() => passwordInput.current?.focus()}
        />
        <Field
          inputRef={passwordInput} label={t.login.password} testID="login.password" value={password} onChangeText={setPassword} secureTextEntry
          textContentType="password" autoComplete="current-password" returnKeyType="go" onSubmitEditing={signIn}
          hint={field.scanned ? t.login.encrypted : t.login.encryptedUnchecked}
        />
        <Button
          title={t.login.signIn} kind="primary" testID="login.submit" busy={busy} onPress={signIn}
          disabled={username.trim() === '' || password === ''}
        />
        {error !== null && <TroubleNotice trouble={error} testID="login.error" />}
        {/* Under the button: it comes and goes by itself, and must not move what somebody is about to press. */}
        {away !== null && error === null && <TroubleNotice trouble={away} trying testID="login.away" />}
      </Section>
      <Section>
        {info?.canRequest && (
          <Button title={t.request.title} onPress={() => router.push('/request')} testID="login.request" />
        )}
        <Button title={t.connect.haveCode} onPress={() => router.push('/join')} testID="login.join" />
        <Button title={t.login.otherFields} onPress={() => router.push('/fields')} testID="login.fields" />
      </Section>
    </Screen>
  );
}
