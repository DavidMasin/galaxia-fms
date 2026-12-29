// Notices by the phone itself, while it is locked or the app is closed. Only a build that has one of the two ways to a
// locked phone can do that (app.config.js, docs/notices.md), and only once the person switched it on. Nothing goes
// through Google or Expo.
//
// Neither way starts the app, and nothing here may: on a locked phone the keychain is shut, and with it the list of
// fields. An app that iOS starts then finds none, and would forget them all with the next one that is added.

import Constants from 'expo-constants';
import type { NotificationResponse } from 'expo-notifications';
import { Linking, Platform } from 'react-native';
import { localPush } from '@modules/local-push';
import type { FieldClient } from '@/api/client';
import { readNoticesOn, readToken, writeNoticesOn } from '@/store/storage';
import { type LockedWays, noWays, type PhoneParts, setUpLocked } from './locked-phone';

// None: this build has no way to a locked phone, so there is nothing to switch on.
export type PhoneState = 'on' | 'off' | 'refused' | 'none';

const built = Constants.expoConfig?.extra?.push as { apple?: boolean; local?: boolean } | undefined;
const parts: PhoneParts = {
  local: built?.local === true ? localPush : null,
  pushToken: built?.apple === true && Platform.OS === 'ios' ? async () => {
    const late = new Promise<never>((_resolve, reject) => {
      setTimeout(() => reject(new Error('Apple gave no push token')), 15000); // Without internet iOS says nothing at all.
    });
    return String((await Promise.race([phone().getDevicePushTokenAsync(), late])).data);
  } : null,
};
const canHear = parts.local !== null || parts.pushToken !== null;

// Loaded only where it is used: in a build without the two ways it stays asleep.
const phone = () => require('expo-notifications') as typeof import('expo-notifications');

export async function phoneState(): Promise<PhoneState> {
  if (!canHear) {
    return 'none';
  }
  if (!(await readNoticesOn())) {
    return 'off';
  }
  return (await phone().getPermissionsAsync()).granted ? 'on' : 'refused';
}

// Asks the phone's own question the first time. After a no the phone does not ask again, so its settings are the way.
export async function turnOn(): Promise<PhoneState> {
  const { granted } = await phone().requestPermissionsAsync({ ios: { allowAlert: true, allowBadge: true, allowSound: true } });
  if (!granted) {
    return 'refused';
  }
  await writeNoticesOn(true);
  return 'on';
}

// One after another, so that a phone that is being set up is not left set up after a sign-out.
let last: Promise<unknown> = Promise.resolve();
function inTurn<T>(work: () => Promise<T>): Promise<T> {
  const next = last.then(work, work);
  last = next;
  return next;
}

// Has the phone hear of notices while it is locked, as far as this field and this build can. Each time the app is at the
// field, as either may have changed.
export const hearLocked = (client: FieldClient): Promise<LockedWays> => inTurn(async () => (
  (await phoneState()) === 'on' ? setUpLocked(client, parts) : noWays
));

// client is null after a sign-out, with which the field has forgotten the phone.
const forgetLocked = (client: FieldClient | null) => inTurn(async () => {
  await parts.local?.clear().catch(() => undefined);
  if (parts.pushToken !== null) {
    await phone().unregisterForNotificationsAsync().catch(() => undefined);
  }
  await client?.request('/api/v1/notices/phone', { method: 'DELETE' }).catch(() => undefined);
});

export async function turnOff(client: FieldClient): Promise<PhoneState> {
  await writeNoticesOn(false);
  await clearPhone();
  await forgetLocked(client);
  return 'off';
}

export async function leftField(fieldId: string): Promise<void> {
  if (canHear) {
    await clearPhone();
    if ((await readToken(fieldId)) === null) {
      await forgetLocked(null);
    }
  }
}

export const openSettings = () => Linking.openSettings();

// The app is open and shows it all, so nothing old stays on the lock screen.
export async function shownInApp(count: number): Promise<void> {
  if (canHear && await readNoticesOn()) {
    await phone().setBadgeCountAsync(count);
    await phone().dismissAllNotificationsAsync();
  }
}

async function clearPhone(): Promise<void> {
  await phone().setBadgeCountAsync(0);
  await phone().dismissAllNotificationsAsync();
}

// Calls back with the kind of each notice of the phone that is pressed, also the one that opened the app.
export function onPressed(open: (kind: string) => void): () => void {
  if (!canHear) {
    return () => undefined;
  }
  const pressed = (response: NotificationResponse) => {
    phone().clearLastNotificationResponse();
    open(String(response.notification.request.content.data?.kind ?? ''));
  };
  const first = phone().getLastNotificationResponse();
  if (first !== null) {
    pressed(first);
  }
  const listening = phone().addNotificationResponseReceivedListener(pressed);
  return () => listening.remove();
}
