import { router } from 'expo-router';
import { Linking } from 'react-native';
import type { Trouble } from '@/store/find';
import { t } from '@/strings';
import { Button, Notice } from './ui';

// Why something did not work, with the way to iOS's settings when that is where it is put right.
export function TroubleNotice({ trouble, trying = false, testID }: { trouble: Trouble; trying?: boolean; testID?: string }) {
  const goesOn = trying && trouble.waiting;
  return (
    <Notice tone={goesOn ? 'warn' : 'bad'} text={goesOn ? `${trouble.text} ${t.noAnswer.trying}` : trouble.text} testID={testID}>
      {trouble.settings && (
        <Button small title={t.noAnswer.settings} onPress={() => Linking.openSettings()} testID="trouble.settings" />
      )}
      {trouble.scan && <Button small title={t.connect.scan} onPress={() => router.push('/scan')} testID="trouble.scan" />}
    </Notice>
  );
}
