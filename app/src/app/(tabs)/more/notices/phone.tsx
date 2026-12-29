import { Stack } from 'expo-router';
import { useEffect, useState } from 'react';
import { AppState } from 'react-native';
import { Button, Notice, Panel, Screen, Txt, useAction } from '@/components/ui';
import { type LockedWays, noWays } from '@/lib/locked-phone';
import { hearLocked, openSettings, type PhoneState, phoneState, turnOff, turnOn } from '@/lib/notices-phone';
import { useClient } from '@/store/session';
import { alertWords } from '@/strings/alerts';

const words = alertWords.phone;

// What tells this person when. The switch is there only in a build that can tell a locked phone.
export default function NoticesOnPhone() {
  const { run, busy, error } = useAction();
  const [state, setState] = useState<PhoneState | null>(null);
  const [ways, setWays] = useState<LockedWays | null>(null);
  const client = useClient();
  useEffect(() => {
    const ask = () => {
      phoneState().then(setState, () => undefined);
    };
    ask();
    // Somebody may come back from the phone's settings.
    const watching = AppState.addEventListener('change', (now) => now === 'active' && ask());
    return () => watching.remove();
  }, []);
  // Also right after it was switched on.
  useEffect(() => {
    let here = true;
    hearLocked(client).then((now) => here && setWays(now), () => undefined);
    return () => {
      here = false;
    };
  }, [client, state]);
  const { wifi, apple, failed } = ways ?? noWays;
  const neither = wifi.length === 0 && !apple;
  const on = state === 'on' || state === 'refused';
  return (
    <Screen id="noticesPhone">
      <Stack.Screen options={{ title: words.title }} />
      <Panel>
        <Txt>{words.open}</Txt>
        {wifi.length > 0 && <Txt testID="noticesPhone.wifi">{words.wifi(wifi.join(', '))}</Txt>}
        {apple && <Txt testID="noticesPhone.apple">{words.apple}</Txt>}
        {neither && <Txt testID="noticesPhone.closed">{words.closed}</Txt>}
        {state === 'on' && ways !== null && neither && !failed && <Txt testID="noticesPhone.fieldNot">{words.fieldNot}</Txt>}
        <Txt variant="small" tone="muted">{words.notStop}</Txt>
      </Panel>
      {state !== null && state !== 'none' && (
        <Button
          title={on ? words.turnOff : words.turnOn} kind={on ? 'plain' : 'primary'} icon="bell" busy={busy === 'switch'}
          testID="noticesPhone.switch" onPress={() => run('switch', async () => setState(await (on ? turnOff(client) : turnOn())))}
        />
      )}
      {error !== null && <Notice text={words.failed} testID="noticesPhone.error" />}
      {failed && <Notice tone="warn" text={words.waysFailed} testID="noticesPhone.waysFailed" />}
      {state === 'refused' && (
        <Notice tone="warn" text={words.refused} testID="noticesPhone.refused">
          <Button small title={words.settings} testID="noticesPhone.settings" onPress={openSettings} />
        </Notice>
      )}
    </Screen>
  );
}
