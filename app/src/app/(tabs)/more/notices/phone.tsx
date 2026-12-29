import { Stack } from 'expo-router';
import { useEffect, useState } from 'react';
import { AppState, Platform } from 'react-native';
import { Button, Notice, Panel, Screen, Txt, useAction } from '@/components/ui';
import { openSettings, type PhoneState, phoneState, turnOff, turnOn } from '@/lib/notices-phone';
import { alertWords } from '@/strings/alerts';

const words = alertWords.phone;

// Whether the phone itself tells while the app is closed, with what that is worth said before the switch.
export default function NoticesOnPhone() {
  const { run, busy, error } = useAction();
  const [state, setState] = useState<PhoneState | null>(null);
  useEffect(() => {
    const ask = () => {
      phoneState().then(setState, () => undefined);
    };
    ask();
    // Somebody may come back from the phone's settings.
    const watching = AppState.addEventListener('change', (now) => now === 'active' && ask());
    return () => watching.remove();
  }, []);
  const on = state === 'on' || state === 'refused';
  const closed = Platform.OS === 'ios' ? words.closed.ios : Platform.OS === 'android' ? words.closed.android : words.closed.web;
  return (
    <Screen id="noticesPhone">
      <Stack.Screen options={{ title: words.title }} />
      <Panel>
        <Txt>{words.open}</Txt>
        <Txt testID="noticesPhone.closed">{closed}</Txt>
        <Txt variant="small" tone="muted">{words.needsWifi}</Txt>
        <Txt variant="small" tone="muted">{words.notStop}</Txt>
      </Panel>
      {state !== null && state !== 'none' && (
        <Button
          title={on ? words.turnOff : words.turnOn} kind={on ? 'plain' : 'primary'} icon="bell" busy={busy === 'switch'}
          testID="noticesPhone.switch" onPress={() => run('switch', async () => setState(await (on ? turnOff() : turnOn())))}
        />
      )}
      {error !== null && <Notice text={words.failed} testID="noticesPhone.error" />}
      {state === 'refused' && (
        <Notice tone="warn" text={words.refused} testID="noticesPhone.refused">
          <Button small title={words.settings} testID="noticesPhone.settings" onPress={openSettings} />
        </Notice>
      )}
    </Screen>
  );
}
