import { useState } from 'react';
import { FieldClient } from '@/api/client';
import { Button, Field, Notice, Screen, Section, Txt, useAction } from '@/components/ui';
import { deviceName, useSession } from '@/store/session';
import { t } from '@/strings';

export default function RequestAccount() {
  const { field } = useSession();
  const { busy, error, run } = useAction();
  const [name, setName] = useState('');
  const [team, setTeam] = useState('');
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [sent, setSent] = useState(false);
  if (field === null) {
    return null;
  }
  const ask = async () => {
    const done = await run('request', () => new FieldClient(field.host, null, field.cert ?? '').post('/api/v1/auth/request', {
      username: username.trim(), password, name: name.trim(), device: deviceName(),
      ...(Number(team) > 0 && { team: Number(team) }),
    }));
    if (done) {
      setPassword('');
      setSent(true);
    }
  };
  if (sent) {
    return <Screen id="request"><Notice tone="good" text={t.request.sent} testID="request.sent" /></Screen>;
  }
  return (
    <Screen id="request">
      <Txt tone="muted">{t.request.intro(field.name)}</Txt>
      <Section>
        <Field label={t.account.name} testID="request.name" value={name} onChangeText={setName} autoComplete="name" />
        <Field label={t.request.team} testID="request.team" value={team} onChangeText={setTeam} keyboardType="number-pad" />
        <Field
          label={t.login.username} testID="request.username" value={username} onChangeText={setUsername}
          autoCapitalize="none" autoCorrect={false} textContentType="username"
        />
        <Field
          label={t.login.newPassword} testID="request.password" value={password} onChangeText={setPassword}
          secureTextEntry textContentType="newPassword" hint={field.scanned ? t.login.encrypted : t.login.encryptedUnchecked}
        />
        <Button
          title={t.request.send} kind="primary" testID="request.submit" busy={busy !== null} onPress={ask}
          disabled={username.trim() === '' || password === '' || name.trim() === ''}
        />
        {error !== null && <Notice text={error} testID="request.error" />}
      </Section>
    </Screen>
  );
}
