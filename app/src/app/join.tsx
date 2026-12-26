// An invitation, from the code a field shows (galaxia://join?…) or typed. Before anything is sent there, the screen
// says which field it is and at what address.

import { router, useLocalSearchParams } from 'expo-router';
import { useCallback, useEffect, useState } from 'react';
import { FieldClient, messageOf } from '@/api/client';
import type { Account, FieldInfo } from '@/api/types';
import { Button, Empty, Field, Notice, Panel, Screen, Section, Txt } from '@/components/ui';
import { normalizeCode, parseAddress, usualAddress } from '@/lib/address';
import { askField, deviceName, useSession } from '@/store/session';
import { enterField } from '@/lib/enter-field';
import { t } from '@/strings';

interface Invite { role: string; roleName: string; team: number; name: string }

export default function Join() {
  const params = useLocalSearchParams<{ host?: string; code?: string; setup?: string; field?: string; name?: string }>();
  const { addField, chooseField, signedIn } = useSession();
  const [address, setAddress] = useState(params.host ?? usualAddress);
  const [code, setCode] = useState(normalizeCode(params.code ?? ''));
  const [found, setFound] = useState<{ host: string; info: FieldInfo; invite: Invite | null } | null>(null);
  const [name, setName] = useState('');
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const look = useCallback(async (typed: string, typedCode: string) => {
    const host = parseAddress(typed);
    if (host === null) {
      setError(t.connect.badAddress);
      return;
    }
    setBusy(true);
    setError(null);
    try {
      const info = await askField(host);
      if (params.field && params.field !== info.id) {
        setError(t.join.otherField(params.name || t.connect.unnamedField, info.name));
        return;
      }
      let invite: Invite | null = null;
      if (typedCode !== '') {
        if (!info.hasAccounts) {
          setError(t.errors.oldGalaxia);
          return;
        }
        invite = await new FieldClient(host, null).post<Invite>('/api/v1/auth/invite', { code: typedCode });
        setName((before) => before || invite?.name || '');
      }
      setFound({ host, info, invite });
    } catch (failure) {
      setError(messageOf(failure));
    } finally {
      setBusy(false);
    }
  }, [params.field, params.name]);

  useEffect(() => {
    if (params.host) {
      look(params.host, normalizeCode(params.code ?? ''));
    }
  }, [params.host, params.code, look]);

  const enter = async () => {
    const field = await addField(found!.host, found!.info);
    const signedInAlready = await chooseField(field);
    if (!signedInAlready && found!.info.canSetUp && params.setup) {
      router.replace({ pathname: '/setup', params: { code: normalizeCode(params.setup) } });
      return;
    }
    if (signedInAlready) {
      enterField();
    } else {
      router.replace('/login');
    }
  };
  const join = async () => {
    setBusy(true);
    setError(null);
    try {
      const answer = await new FieldClient(found!.host, null).post<{ token: string; account: Account }>(
        '/api/v1/auth/join', { code, username: username.trim(), password, name: name.trim(), device: deviceName() },
      );
      const field = await addField(found!.host, found!.info);
      await signedIn(field, answer.token, answer.account);
      enterField();
    } catch (failure) {
      setError(messageOf(failure));
    } finally {
      setBusy(false);
    }
  };

  if (found === null) {
    return (
      <Screen id="join">
        {busy && params.host ? <Empty text="" loading /> : (
          <Section>
            <Txt tone="muted">{t.join.intro}</Txt>
            <Field
              label={t.join.code} testID="join.code" value={code} onChangeText={(text) => setCode(normalizeCode(text))}
              autoCapitalize="characters" autoCorrect={false} hint={t.join.codeHint}
            />
            <Field
              label={t.connect.address} testID="join.address" value={address} onChangeText={setAddress}
              autoCapitalize="none" autoCorrect={false} keyboardType="url"
            />
            <Button title={t.next} kind="primary" testID="join.next" busy={busy} onPress={() => look(address, code)} />
          </Section>
        )}
        {error !== null && <Notice text={error} testID="join.error" />}
      </Screen>
    );
  }
  return (
    <Screen id="join">
      <Panel>
        <Txt variant="title">{found.info.name || t.connect.unnamedField}</Txt>
        <Txt tone="muted">{found.host}</Txt>
        {found.invite !== null && (
          <Txt>{t.join.invitedAs(found.invite.roleName, found.invite.team)}</Txt>
        )}
      </Panel>
      {found.invite === null
        ? <Button title={t.join.addField} kind="primary" onPress={enter} testID="join.add" />
        : (
          <Section>
            <Field label={t.account.name} testID="join.name" value={name} onChangeText={setName} autoComplete="name" />
            <Field
              label={t.login.username} testID="join.username" value={username} onChangeText={setUsername}
              autoCapitalize="none" autoCorrect={false} textContentType="username"
            />
            <Field
              label={t.login.newPassword} testID="join.password" value={password} onChangeText={setPassword}
              secureTextEntry textContentType="newPassword" hint={t.login.plainHttp}
            />
            <Button
              title={t.join.join} kind="primary" busy={busy} testID="join.submit" onPress={join}
              disabled={username.trim() === '' || password === ''}
            />
          </Section>
        )}
      {error !== null && <Notice text={error} testID="join.error" />}
    </Screen>
  );
}
