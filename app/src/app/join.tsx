// An invitation, from the code a field shows (galaxia://join?…) or typed. Before anything is sent there, the screen
// says which field it is and at what address.

import { router, useLocalSearchParams } from 'expo-router';
import { useCallback, useEffect, useRef, useState } from 'react';
import { FieldClient, FieldError, messageOf } from '@/api/client';
import { TroubleNotice } from '@/components/trouble';
import { useAgain } from '@/lib/use-again';
import { explain, type Trouble } from '@/store/find';
import type { Account } from '@/api/types';
import { Button, Empty, Field, Notice, Panel, Screen, Section, Txt } from '@/components/ui';
import { CheckCode } from '@/components/check-code';
import { isCertificate } from '@/lib/certificate';
import { normalizeCode, parseAddress, usualAddress } from '@/lib/address';
import { askField, deviceName, type FoundField, useSession } from '@/store/session';
import { suggestedUsername } from '@/lib/first-screen';
import { enterField, learnField } from '@/lib/enter-field';
import { t } from '@/strings';
import { firstWords } from '@/strings/app-first';

interface Invite { role: string; roleName: string; team: number; name: string }

export default function Join() {
  const params = useLocalSearchParams<{
    host?: string; code?: string; setup?: string; field?: string; name?: string; cert?: string;
  }>();
  const { fields, addField, chooseField, signedIn, leaveDemo } = useSession();
  // An invitation is to a real field.
  useEffect(leaveDemo, [leaveDemo]);
  const [address, setAddress] = useState(params.host ?? usualAddress);
  const [code, setCode] = useState(normalizeCode(params.code ?? ''));
  const [found, setFound] = useState<{ host: string; info: FoundField; invite: Invite | null } | null>(null);
  const [name, setName] = useState('');
  // Until somebody types one it follows the name.
  const [typedUsername, setUsername] = useState<string | null>(null);
  const username = typedUsername ?? suggestedUsername(name);
  const [password, setPassword] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  // Nothing answers at the address of a scanned code. The app goes on asking.
  const [away, setAway] = useState<Trouble | null>(null);

  const known = useRef(fields);
  known.current = fields;

  const look = useCallback(async (typed: string, typedCode: string, again = false) => {
    const host = parseAddress(typed);
    if (host === null) {
      setError(t.connect.badAddress);
      return;
    }
    // A code says whom to expect at its own address; another address is one that was typed.
    const scanned = typed === params.host && params.cert ? params.cert : '';
    if (scanned !== '' && !isCertificate(scanned)) {
      setError(t.scan.wrong);
      return;
    }
    if (!again) {
      setBusy(true);
      setAway(null);
    }
    setError(null);
    try {
      const info = await askField(host, scanned);
      setAway(null);
      if (params.field && params.field !== info.id) {
        setError(t.join.otherField(params.name || t.connect.unnamedField, info.name));
        return;
      }
      // Nobody who only says to be a field this phone knows gets a password.
      const before = known.current.find((other) => other.id === info.id)?.cert;
      if (scanned === '' && before && before !== info.cert) {
        setError(t.errors.otherCertificate);
        return;
      }
      let invite: Invite | null = null;
      if (typedCode !== '') {
        if (!info.hasAccounts) {
          setError(t.errors.oldGalaxia);
          return;
        }
        invite = await new FieldClient(host, null, info.cert).post<Invite>('/api/v1/auth/invite', { code: typedCode });
        setName((before) => before || invite?.name || '');
      }
      setFound({ host, info, invite });
    } catch (failure) {
      const other = scanned !== '' && failure instanceof FieldError && failure.otherCertificate;
      if (failure instanceof FieldError && failure.noAnswer) {
        setAway(await explain(failure, host, scanned));
      } else {
        setAway(null);
        setError(other ? t.join.otherCertificate : messageOf(failure));
      }
    } finally {
      setBusy(false);
    }
  }, [params.host, params.field, params.name, params.cert]);

  useEffect(() => {
    if (params.host) {
      look(params.host, normalizeCode(params.code ?? ''));
    }
  }, [params.host, params.code, look]);

  // Whoever scans the code with the iPhone's camera is asked about the local network only now, and may have to join the
  // Wi-Fi first. What was typed waits for the person.
  const trying = away !== null && found === null && !busy && address === params.host;
  useAgain(() => look(address, code, true), 3000, trying);

  const scanned = found !== null && found.info.cert !== '' && found.info.cert === params.cert;
  const enter = async () => {
    const field = await addField(found!.host, found!.info, scanned);
    const signedInAlready = await chooseField(field);
    if (!signedInAlready && found!.info.canSetUp && params.setup) {
      router.replace({ pathname: '/setup', params: { code: normalizeCode(params.setup) } });
      return;
    }
    if (signedInAlready) {
      await enterField(fields.find((other) => other.id === field.id) ?? field);
    } else {
      router.replace('/login');
    }
  };
  const join = async () => {
    setBusy(true);
    setError(null);
    try {
      const answer = await new FieldClient(found!.host, null, found!.info.cert).post<{ token: string; account: Account }>(
        '/api/v1/auth/join', { code, username: username.trim(), password, name: name.trim(), device: deviceName() },
      );
      const field = await addField(found!.host, found!.info, scanned);
      await learnField(field.id, new FieldClient(field.host, answer.token, field.cert ?? ''), answer.account);
      await signedIn(field, answer.token, answer.account);
      await enterField({ id: field.id, role: answer.account.role });
    } catch (failure) {
      setError(messageOf(failure));
    } finally {
      setBusy(false);
    }
  };

  const before = found === null ? undefined : fields.find((other) => other.id === found.info.id)?.cert;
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
        {away !== null && <TroubleNotice trouble={away} trying={trying} testID="join.away" />}
        {error !== null && <Notice text={error} testID="join.error" />}
      </Screen>
    );
  }
  return (
    <Screen id="join">
      <Panel>
        <Txt variant="title">{found.info.name || t.connect.unnamedField}</Txt>
        <Txt tone="muted">{found.host}</Txt>
        {!scanned && <CheckCode cert={found.info.cert} />}
        {found.invite !== null && (
          <Txt>{t.join.invitedAs(found.invite.roleName, found.invite.team)}</Txt>
        )}
      </Panel>
      {scanned && before && before !== found.info.cert && <Notice tone="warn" text={t.join.newCertificate} testID="join.newCertificate" />}
      {found.invite === null
        ? <Button title={t.join.addField} kind="primary" onPress={() => enter().catch((failure) => setError(messageOf(failure)))} testID="join.add" />
        : (
          <Section>
            <Field label={t.account.name} testID="join.name" value={name} onChangeText={setName} autoComplete="name" />
            <Field
              label={t.login.username} testID="join.username" value={username} onChangeText={setUsername}
              autoCapitalize="none" autoCorrect={false} textContentType="username" hint={firstWords.usernameHint}
            />
            <Field
              label={t.login.newPassword} testID="join.password" value={password} onChangeText={setPassword}
              secureTextEntry textContentType="newPassword" hint={scanned ? t.login.encrypted : t.login.encryptedUnchecked}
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
