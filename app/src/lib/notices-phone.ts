// Notices by the phone itself, which the person switches on. They are made on the phone from what the field's computer
// answers. No push token is asked for and nothing goes through Apple, Google or Expo: see docs/notices.md.

import * as BackgroundTask from 'expo-background-task';
import * as Notifications from 'expo-notifications';
import * as TaskManager from 'expo-task-manager';
import { AppState, Linking, Platform } from 'react-native';
import { FieldClient } from '@/api/client';
import { readFields, readNoticesOn, readNoticesTold, readToken, writeNoticesOn, writeNoticesTold } from '@/store/storage';
import { isNotices, newestId, phoneNews } from './notices';
import { timeOfDay } from './words';

export type PhoneState = 'on' | 'off' | 'refused' | 'none';

const taskName = 'galaxia.notices';
const channel = 'notices';

// How the phone looks when nobody has the app open. iOS and Android choose when.
async function look(): Promise<void> {
  if (AppState.currentState === 'active' || !(await readNoticesOn())) {
    return; // An open app tells by itself.
  }
  const field = (await readFields()).at(0);
  // Without the field's certificate the token goes nowhere. On a locked iPhone this read fails, and the look ends here.
  const token = field?.cert ? await readToken(field.id) : null;
  if (!field?.cert || token === null) {
    return;
  }
  const answer = await new FieldClient(field.host, token, field.cert).get<unknown>('/api/v1/notices', 8000);
  if (!isNotices(answer)) {
    return;
  }
  const told = await readNoticesTold(field.id);
  await writeNoticesTold(field.id, Math.max(told, newestId(answer.notices)));
  for (const { id, title, body, kind } of phoneNews(answer, told, timeOfDay)) {
    await Notifications.scheduleNotificationAsync({
      identifier: id, content: { title, body, data: { kind } }, trigger: Platform.OS === 'android' ? { channelId: channel } : null,
    });
  }
}

// Has to be there as soon as the app's code is, as the phone may start the app only for this.
TaskManager.defineTask(taskName, async () => {
  try {
    await look();
    return BackgroundTask.BackgroundTaskResult.Success;
  } catch {
    return BackgroundTask.BackgroundTaskResult.Failed; // Not at the field, or the phone is locked.
  }
});

export async function phoneState(): Promise<PhoneState> {
  if (!(await readNoticesOn())) {
    return 'off';
  }
  return (await Notifications.getPermissionsAsync()).granted ? 'on' : 'refused';
}

// Asks the phone's own question the first time. After a no the phone does not ask again, so its settings are the way.
export async function turnOn(): Promise<PhoneState> {
  if (Platform.OS === 'android') {
    // Android asks only once there is a channel.
    await Notifications.setNotificationChannelAsync(channel, {
      name: 'Notices', importance: Notifications.AndroidImportance.DEFAULT,
    });
  }
  const { granted } = await Notifications.requestPermissionsAsync({
    ios: { allowAlert: true, allowBadge: true, allowSound: true },
  });
  if (!granted) {
    return 'refused';
  }
  await BackgroundTask.registerTaskAsync(taskName, { minimumInterval: 15 });
  await writeNoticesOn(true);
  return 'on';
}

export async function turnOff(): Promise<PhoneState> {
  await writeNoticesOn(false);
  await clearPhone();
  if (await TaskManager.isTaskRegisteredAsync(taskName)) {
    await BackgroundTask.unregisterTaskAsync(taskName);
  }
  return 'off';
}

export const openSettings = () => Linking.openSettings();

// The app is open and shows it all, so nothing old stays on the lock screen.
export async function shownInApp(fieldId: string, count: number, newest: number): Promise<void> {
  if (await readNoticesOn()) {
    await Notifications.setBadgeCountAsync(count);
    await Notifications.dismissAllNotificationsAsync();
    if (newest > await readNoticesTold(fieldId)) {
      await writeNoticesTold(fieldId, newest);
    }
  }
}

export async function clearPhone(): Promise<void> {
  await Notifications.setBadgeCountAsync(0);
  await Notifications.dismissAllNotificationsAsync();
}

// Calls back with the kind of each notice of the phone that is pressed, also the one that opened the app.
export function onPressed(open: (kind: string) => void): () => void {
  const pressed = (response: Notifications.NotificationResponse) => {
    Notifications.clearLastNotificationResponse();
    open(String(response.notification.request.content.data?.kind ?? ''));
  };
  const first = Notifications.getLastNotificationResponse();
  if (first !== null) {
    pressed(first);
  }
  const listening = Notifications.addNotificationResponseReceivedListener(pressed);
  return () => listening.remove();
}
