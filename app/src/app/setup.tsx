// The first account of a field nobody owns yet. Whoever makes it is the field's admin.

import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { FieldClient } from '@/api/client';
import type { Account } from '@/api/types';
import { Button, Field, Notice, Screen, Section, Txt, useAction } from '@/components/ui';
import { normalizeCode } from '@/lib/address';
import { deviceName, type FoundField, useSession } from '@/store/session';
import { enterField, learnField } from '@/lib/enter-field';
import { t } from '@/strings';

export default function SetUp() {
  const { field, addField, signedIn } = useSession();
  const { busy, error, run } = useAction();
  const params = useLocalSearchParams<{ code?: string }>();
  const [code, setCode] = useState(params.code ?? '');
  const [fieldName, setFieldName] = useState('');
  const [name, setName] = useState('');
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  if (field === null) {
    return null;
  }
  const make = () => run('setup', async () => {
    const answer = await new FieldClient(field.host, null, field.cert ?? '').post<{
      token: string; account: Account; field: { id: string; name: string };
    }>('/api/v1/auth/setup', {
      username: username.trim(), password, name: name.trim(), code, device: deviceName(), fieldName: fieldName.trim(),
    });
    const named = await addField(field.host, { ...answer.field, cert: field.cert ?? '' } as FoundField);
    await learnField(named.id, new FieldClient(field.host, answer.token, field.cert ?? ''), answer.account);
    await signedIn(named, answer.token, answer.account);
    await enterField({ id: named.id, role: answer.account.role });
  });
  return (
    <Screen id="setup">
      <Txt tone="muted">{t.setup.intro}</Txt>
      <Section>
        <Field
          label={t.setup.code} testID="setup.code" value={code} onChangeText={(text) => setCode(normalizeCode(text))}
          autoCapitalize="characters" autoCorrect={false} hint={t.setup.codeHint}
        />
        <Field label={t.setup.fieldName} testID="setup.fieldName" value={fieldName} onChangeText={setFieldName} />
        <Field label={t.account.name} testID="setup.name" value={name} onChangeText={setName} autoComplete="name" />
        <Field
          label={t.login.username} testID="setup.username" value={username} onChangeText={setUsername}
          autoCapitalize="none" autoCorrect={false} textContentType="username"
        />
        <Field
          label={t.login.newPassword} testID="setup.password" value={password} onChangeText={setPassword}
          secureTextEntry textContentType="newPassword" hint={field.scanned ? t.login.encrypted : t.login.encryptedUnchecked}
        />
        <Button
          title={t.setup.make} kind="primary" testID="setup.submit" busy={busy !== null} onPress={make}
          disabled={code === '' || username.trim() === '' || password === ''}
        />
        {error !== null && <Notice text={error} testID="setup.error" />}
      </Section>
    </Screen>
  );
}
