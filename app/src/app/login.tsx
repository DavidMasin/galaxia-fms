import { router } from 'expo-router';
import { useEffect, useState } from 'react';
import { View } from 'react-native';
import { FieldClient, messageOf } from '@/api/client';
import type { Account } from '@/api/types';
import { CheckCode } from '@/components/check-code';
import { Mark } from '@/components/mark';
import { Button, Field, Notice, Panel, Screen, Section, Txt } from '@/components/ui';
import { askField, deviceName, type FoundField, useSession } from '@/store/session';
import { enterField } from '@/lib/enter-field';
import { t } from '@/strings';
import { space } from '@/theme';

export default function Login() {
  const { field, signedIn, signedOut, chooseField } = useSession();
  const [info, setInfo] = useState<FoundField | null>(null);
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const host = field?.host;
  const cert = field?.cert;
  const id = field?.id;

  useEffect(() => {
    if (host !== undefined) {
      askField(host, cert).then(async (now) => {
        setInfo(now);
        if (!cert && now.cert !== '' && now.id === id) {
          // Saved by an app from before HTTPS: from here on it is this certificate.
          await chooseField({ ...field!, cert: now.cert });
        }
      }).catch((failure) => setError(messageOf(failure)));
    }
    // Asked once for each field, not whenever its name or the time it was used changes.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id, host, cert]);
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
      if (now.id !== field.id) {
        setError(t.login.otherField(now.name));
        return;
      }
      const answer = await new FieldClient(field.host, null, now.cert).post<{ token: string; account: Account }>(
        '/api/v1/auth/login', { username: username.trim(), password, device: deviceName() },
      );
      setPassword('');
      await signedIn(field, answer.token, answer.account);
      enterField();
    } catch (failure) {
      setError(messageOf(failure));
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
        />
        <Field
          label={t.login.password} testID="login.password" value={password} onChangeText={setPassword} secureTextEntry
          textContentType="password" autoComplete="current-password" returnKeyType="go" onSubmitEditing={signIn}
          hint={field.scanned ? t.login.encrypted : t.login.encryptedUnchecked}
        />
        <Button
          title={t.login.signIn} kind="primary" testID="login.submit" busy={busy} onPress={signIn}
          disabled={username.trim() === '' || password === ''}
        />
        {error !== null && <Notice text={error} testID="login.error" />}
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
